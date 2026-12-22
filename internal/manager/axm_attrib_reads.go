package manager

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template/parse"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-127): which subscriber attributes a campaign's mail reads, for the pre-send window.
//
// The rule is narrow on purpose. Only two shapes are recognized as reading one attribute:
// .Subscriber.Attribs.<key>[.<sub>…] where "." (or "$") is the message, and
// index .Subscriber.Attribs "<key>" ["<sub>" …] with string keys. Every other read of the
// subscriber's attributes cannot be told apart (with or range over .Subscriber or its Attribs,
// the attributes or the subscriber assigned to a variable, given to a function or a template, a
// dynamic index, .Attribs or .Subscriber where "." is something else, a variable that holds the
// message): the part it is in is then "unknown", and the window gives no count for that part.
//
// A read is "guarded" (no empty-value warning) only in these shapes: X | default …,
// default … X, or X …, and if X / with X with X alone as the condition, which also guards the
// same X inside. Anything else is a plain read.

// Parts of a campaign's mail.
const (
	AttribPartSubject = "subject"
	AttribPartBody    = "body"
	AttribPartAltBody = "altbody"
	AttribPartHeader  = "header"
	// AttribPartTemplate is the campaign's template around the body (a render cause only).
	AttribPartTemplate = "template"
)

// AttribPartReads is what one part of the mail reads.
type AttribPartReads struct {
	Part string
	// Header is the header's name for AttribPartHeader.
	Header string
	// Keys are the attribute paths read without a guard; Guarded those read only under one.
	Keys, Guarded [][]string
	// Unknown: the part reads the attributes in a way that cannot be told (see above).
	Unknown bool
}

// msgFuncs are the template functions that take the message and read no attribute.
var msgFuncs = map[string]bool{
	"TrackLink": true, "TrackView": true, "UnsubscribeURL": true, "ManageURL": true,
	"OptinURL": true, "MessageURL": true,
}

// AttribReads compiles the campaign as the sender does and tells, part by part, which
// subscriber attributes its mail reads.
func (m *Manager) AttribReads(c *models.Campaign) ([]AttribPartReads, error) {
	msg, err := m.prepareCheck(c, models.Subscriber{}, models.CampaignStatusRunning, nil, false)
	if err != nil {
		return nil, err
	}
	return attribReads(msg.Campaign), nil
}

// attribReads reads the parse trees of a compiled campaign.
func attribReads(c *models.Campaign) []AttribPartReads {
	var out []AttribPartReads
	if c.SubjectTpl != nil {
		lookup := func(name string) *parse.Tree {
			if t := c.SubjectTpl.Lookup(name); t != nil {
				return t.Tree
			}
			return nil
		}
		r := walkAttribs(lookup, models.ContentTpl)
		r.Part = AttribPartSubject
		out = append(out, r)
	}
	if c.Tpl != nil {
		lookup := func(name string) *parse.Tree {
			if t := c.Tpl.Lookup(name); t != nil {
				return t.Tree
			}
			return nil
		}
		body := walkAttribs(lookup, models.BaseTpl)
		body.Part = AttribPartBody
		// The alternative body goes to the same people: it counts as the body.
		if c.AltBodyTpl != nil {
			alt := walkAttribs(func(name string) *parse.Tree {
				if t := c.AltBodyTpl.Lookup(name); t != nil {
					return t.Tree
				}
				return nil
			}, models.ContentTpl)
			body.Keys = mergePaths(body.Keys, alt.Keys)
			body.Guarded = mergePaths(body.Guarded, alt.Guarded)
			body.Unknown = body.Unknown || alt.Unknown
		}
		body.Guarded = withoutPaths(body.Guarded, body.Keys)
		out = append(out, body)
	}
	for i, set := range c.HeaderTpls {
		names := make([]string, 0, len(set))
		for h := range set {
			names = append(names, h)
		}
		slices.Sort(names)
		for _, h := range names {
			tpl := c.HeaderTpls[i][h]
			if tpl == nil {
				continue
			}
			r := walkAttribs(func(name string) *parse.Tree {
				if t := tpl.Lookup(name); t != nil {
					return t.Tree
				}
				return nil
			}, models.ContentTpl)
			r.Part, r.Header = AttribPartHeader, h
			out = append(out, r)
		}
	}
	return out
}

// walkAttribs walks the template named root and what it calls.
func walkAttribs(lookup func(string) *parse.Tree, root string) AttribPartReads {
	w := &attribWalker{lookup: lookup, seen: map[string]bool{}, keys: map[string][]string{}, guarded: map[string][]string{}}
	if t := lookup(root); t != nil {
		w.seen[root+"|true"] = true
		w.list(t.Root, scope{dotMsg: true, msgVars: map[string]bool{"$": true}})
	}
	out := AttribPartReads{Unknown: w.unknown}
	for _, k := range sortedPathKeys(w.keys) {
		out.Keys = append(out.Keys, w.keys[k])
	}
	for _, k := range sortedPathKeys(w.guarded) {
		if _, ok := w.keys[k]; !ok {
			out.Guarded = append(out.Guarded, w.guarded[k])
		}
	}
	return out
}

// scope is where a node is: whether "." is the message, which variables hold the message ("$"
// when the template was entered with it), the attribute paths guarded here.
type scope struct {
	dotMsg  bool
	msgVars map[string]bool
	guards  []string
}

func (s scope) with(dotMsg bool, guard string) scope {
	out := scope{dotMsg: dotMsg, msgVars: s.msgVars, guards: s.guards}
	if guard != "" {
		out.guards = append(slices.Clone(s.guards), guard)
	}
	return out
}

type attribWalker struct {
	lookup        func(string) *parse.Tree
	seen          map[string]bool
	keys, guarded map[string][]string
	unknown       bool
}

func pathKey(p []string) string { return strings.Join(p, "\x00") }

func (w *attribWalker) read(path []string, guarded bool, sc scope) {
	k := pathKey(path)
	if guarded || slices.Contains(sc.guards, k) {
		w.guarded[k] = path
		return
	}
	w.keys[k] = path
}

func (w *attribWalker) list(l *parse.ListNode, sc scope) {
	if l == nil {
		return
	}
	for _, n := range l.Nodes {
		switch x := n.(type) {
		case *parse.ActionNode:
			w.pipe(x.Pipe, sc, false)
			w.declare(x.Pipe, sc)
		case *parse.IfNode:
			guard := w.condition(x.Pipe, sc)
			w.declare(x.Pipe, sc)
			w.list(x.List, sc.with(sc.dotMsg, guard))
			w.list(x.ElseList, sc)
		case *parse.WithNode:
			guard := w.condition(x.Pipe, sc)
			msg := w.isMsg(x.Pipe, sc)
			w.declare(x.Pipe, sc)
			w.list(x.List, sc.with(msg, guard))
			w.list(x.ElseList, sc)
		case *parse.RangeNode:
			w.pipe(x.Pipe, sc, false)
			w.declare(x.Pipe, sc)
			w.list(x.List, sc.with(false, ""))
			w.list(x.ElseList, sc)
		case *parse.TemplateNode:
			msg := x.Pipe != nil && w.isMsg(x.Pipe, sc)
			if x.Pipe != nil && !msg {
				w.pipe(x.Pipe, sc, false)
			}
			key := x.Name + "|" + strconv.FormatBool(msg)
			if w.seen[key] {
				continue
			}
			w.seen[key] = true
			if t := w.lookup(x.Name); t != nil {
				w.list(t.Root, scope{dotMsg: msg, msgVars: map[string]bool{"$": msg}})
			}
		}
	}
}

// condition walks the condition of an if or with and returns the attribute path it guards:
// the condition is that path alone.
func (w *attribWalker) condition(p *parse.PipeNode, sc scope) string {
	if path, ok := w.soleAttrib(p, sc); ok {
		w.read(path, true, sc)
		return pathKey(path)
	}
	w.pipe(p, sc, false)
	return ""
}

// soleAttrib tells whether a pipe is one recognized attribute read and nothing else.
func (w *attribWalker) soleAttrib(p *parse.PipeNode, sc scope) ([]string, bool) {
	if p == nil || len(p.Cmds) != 1 {
		return nil, false
	}
	args := p.Cmds[0].Args
	if len(args) == 1 {
		if path, kind := w.classify(args[0], sc); kind == readKey {
			return path, true
		}
	}
	if path, kind := w.index(args, sc); kind == readKey {
		return path, true
	}
	return nil, false
}

// isMsg tells whether a pipe's value is the message itself.
func (w *attribWalker) isMsg(p *parse.PipeNode, sc scope) bool {
	if p == nil || len(p.Cmds) != 1 || len(p.Cmds[0].Args) != 1 {
		return false
	}
	switch x := p.Cmds[0].Args[0].(type) {
	case *parse.DotNode:
		return sc.dotMsg
	case *parse.VariableNode:
		return len(x.Ident) == 1 && sc.msgVars[x.Ident[0]]
	}
	return false
}

// declare records the variables a pipe declares: they hold the message when its value is the
// message, and no longer otherwise. A variable that holds the message is a way of reading the
// subscriber this walker does not follow (see the field rule).
func (w *attribWalker) declare(p *parse.PipeNode, sc scope) {
	if p == nil || len(p.Decl) == 0 {
		return
	}
	msg := w.isMsg(p, sc)
	for _, v := range p.Decl {
		if msg {
			sc.msgVars[v.Ident[0]] = true
		} else if v.Ident[0] != "$" {
			delete(sc.msgVars, v.Ident[0])
		}
	}
}

// Kinds of a node read.
const (
	readNone    = iota // reads no attribute
	readKey            // one recognized attribute path
	readUnknown        // reads the attributes in a way that cannot be told
	readMsg            // the message itself
)

// classify tells what an argument node reads.
func (w *attribWalker) classify(n parse.Node, sc scope) ([]string, int) {
	switch x := n.(type) {
	case *parse.DotNode:
		if sc.dotMsg {
			return nil, readMsg
		}
	case *parse.FieldNode:
		if sc.dotMsg {
			return msgPath(x.Ident)
		}
		return nil, foreignPath(x.Ident)
	case *parse.VariableNode:
		if x.Ident[0] == "$" && sc.msgVars["$"] {
			if len(x.Ident) == 1 {
				return nil, readMsg
			}
			return msgPath(x.Ident[1:])
		}
		if sc.msgVars[x.Ident[0]] {
			if len(x.Ident) == 1 {
				return nil, readMsg
			}
			// Through a variable that holds the message: not followed.
			if slices.Contains(x.Ident[1:], "Subscriber") {
				return nil, readUnknown
			}
			return nil, readNone
		}
		return nil, foreignPath(x.Ident[1:])
	case *parse.ChainNode:
		if slices.Contains(x.Field, "Subscriber") || slices.Contains(x.Field, "Attribs") {
			return nil, readUnknown
		}
	}
	return nil, readNone
}

// msgPath classifies a field path from the message.
func msgPath(ids []string) ([]string, int) {
	if len(ids) == 0 || ids[0] != "Subscriber" {
		return nil, readNone
	}
	if len(ids) == 1 {
		return nil, readUnknown
	}
	if ids[1] != "Attribs" {
		return nil, readNone
	}
	if len(ids) == 2 {
		return nil, readUnknown
	}
	return slices.Clone(ids[2:]), readKey
}

// foreignPath classifies a field path from something that is not the message: one that names the
// subscriber or attributes cannot be told.
func foreignPath(ids []string) int {
	if slices.Contains(ids, "Subscriber") || slices.Contains(ids, "Attribs") {
		return readUnknown
	}
	return readNone
}

// index reads index .Subscriber.Attribs "a" "b" …: the path, or unknown when a key is not a
// string literal. readNone when the command is not an index of the attributes.
func (w *attribWalker) index(args []parse.Node, sc scope) ([]string, int) {
	if len(args) < 3 {
		return nil, readNone
	}
	id, ok := args[0].(*parse.IdentifierNode)
	if !ok || id.Ident != "index" {
		return nil, readNone
	}
	var base []string
	switch x := args[1].(type) {
	case *parse.FieldNode:
		if !sc.dotMsg {
			return nil, readNone
		}
		base = x.Ident
	case *parse.VariableNode:
		if x.Ident[0] != "$" || !sc.msgVars["$"] {
			return nil, readNone
		}
		base = x.Ident[1:]
	default:
		return nil, readNone
	}
	if len(base) < 2 || base[0] != "Subscriber" || base[1] != "Attribs" {
		return nil, readNone
	}
	path := slices.Clone(base[2:])
	for _, a := range args[2:] {
		s, ok := a.(*parse.StringNode)
		if !ok {
			return nil, readUnknown
		}
		path = append(path, s.Text)
	}
	return path, readKey
}

// guardFuncs give a value of their own when an argument is empty, without an error.
var guardFuncs = map[string]bool{"default": true, "or": true}

// pipe walks the commands of a pipe. guarded: its value is guarded by the caller.
func (w *attribWalker) pipe(p *parse.PipeNode, sc scope, guarded bool) {
	if p == nil {
		return
	}
	for i, cmd := range p.Cmds {
		// X | default …: the value of the command before is the last argument of default.
		nextGuards := i+1 < len(p.Cmds) && isGuardCmd(p.Cmds[i+1])
		w.command(cmd, sc, guarded || nextGuards)
	}
}

func isGuardCmd(c *parse.CommandNode) bool {
	if len(c.Args) == 0 {
		return false
	}
	id, ok := c.Args[0].(*parse.IdentifierNode)
	return ok && guardFuncs[id.Ident]
}

func (w *attribWalker) command(c *parse.CommandNode, sc scope, guarded bool) {
	if len(c.Args) == 0 {
		return
	}
	if path, kind := w.index(c.Args, sc); kind != readNone {
		if kind == readKey {
			w.read(path, guarded && len(c.Args) == 3, sc)
		} else {
			w.unknown = true
		}
		return
	}
	fn := ""
	if id, ok := c.Args[0].(*parse.IdentifierNode); ok {
		fn = id.Ident
	}
	for i, a := range c.Args {
		if i == 0 && fn != "" {
			continue
		}
		switch x := a.(type) {
		case *parse.PipeNode:
			w.pipe(x, sc, fn != "" && guardFuncs[fn])
			continue
		case *parse.ChainNode:
			if p, ok := x.Node.(*parse.PipeNode); ok {
				w.pipe(p, sc, false)
			}
		}
		path, kind := w.classify(a, sc)
		switch kind {
		case readKey:
			// The only argument of the command is its value, which the caller may guard.
			w.read(path, (fn != "" && guardFuncs[fn]) || (fn == "" && len(c.Args) == 1 && guarded), sc)
		case readUnknown:
			w.unknown = true
		case readMsg:
			// The message given to a function that reads no attribute is fine; printed or given
			// to anything else, it may read them all.
			if fn == "" || !msgFuncs[fn] {
				w.unknown = true
			}
		}
	}
}

func sortedPathKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func mergePaths(a, b [][]string) [][]string {
	seen := map[string]bool{}
	var out [][]string
	for _, p := range append(slices.Clone(a), b...) {
		if k := pathKey(p); !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(x, y []string) int { return strings.Compare(pathKey(x), pathKey(y)) })
	return out
}

func withoutPaths(a, drop [][]string) [][]string {
	d := map[string]bool{}
	for _, p := range drop {
		d[pathKey(p)] = true
	}
	var out [][]string
	for _, p := range a {
		if !d[pathKey(p)] {
			out = append(out, p)
		}
	}
	return out
}

// AttribCheck is what the pre-send window says about the subscriber attributes a campaign's mail
// reads (AXM, LST-127).
type AttribCheck struct {
	// Parts is what each part of the mail reads.
	Parts []AttribPartReads
	// Unknown are the parts (subject, body, header) that read the attributes in a way that
	// cannot be told: no count of people is given then.
	Unknown []string
	// Keys are the attribute paths read without a guard in any part, Guarded the others.
	Keys, Guarded [][]string
	// NoValue: the subject or a header prints "<no value>" for someone (nil when not).
	NoValue *NoValue
	// Skip: the mail cannot be rendered for someone, and the sender would skip that person.
	Skip *RenderSkip
}

// NoValue is a subject or header that comes out with "<no value>".
type NoValue struct {
	Part   string
	Header string
	// Keys are the paths that part reads without a guard (those that print "<no value>" when
	// missing); Text the part as it comes out for a subscriber without attributes.
	Keys [][]string
	Text string
	// Sampled: a real recipient of the sample got it (not only the subscriber without attributes).
	Sampled bool
}

// RenderSkip is a mail that cannot be rendered for some people.
type RenderSkip struct {
	Cause RenderCause
	// Bare: it cannot be rendered for a subscriber without any attribute.
	Bare bool
	// Sampled people were rendered, Failed of them could not be.
	Sampled, Failed int
	// Missing is the attribute path whose absence alone makes the mail fail for a recipient
	// for whom it renders, nil when no such path was found.
	Missing []string
}

// NoValueText is what text/template prints for a missing value.
const NoValueText = "<no value>"

// CheckAttribs compiles the campaign as the sender does and tells which attributes its mail
// reads, whether its subject or headers come out with "<no value>", and whether it cannot be
// rendered for someone: bare is a subscriber without attributes, sample some of the real
// recipients, statuses those the sender may read the campaign in (SendStatuses). It writes
// nothing and loads no files.
func (m *Manager) CheckAttribs(c *models.Campaign, bare models.Subscriber, sample []models.Subscriber, statuses []string) (AttribCheck, error) {
	var out AttribCheck
	first, err := m.prepareCheck(c, bare, statuses[0], nil, false)
	if err != nil {
		return out, err
	}
	out.Parts = attribReads(first.Campaign)
	var keys, guarded [][]string
	for _, p := range out.Parts {
		if p.Unknown {
			name := p.Part
			if p.Part == AttribPartHeader {
				name += ":" + p.Header
			}
			out.Unknown = append(out.Unknown, name)
		}
		keys = mergePaths(keys, p.Keys)
		guarded = mergePaths(guarded, p.Guarded)
	}
	out.Keys, out.Guarded = keys, withoutPaths(guarded, keys)

	// render renders the whole mail as the sender does, and the subject and headers each on
	// their own (a body that fails does not hide them).
	render := func(sub models.Subscriber, status string) (Envelope, error) {
		msg, err := m.prepareCheck(c, sub, status, nil, false)
		if err != nil {
			return Envelope{}, err
		}
		if err := msg.render(); err != nil {
			return envelopeParts(msg), err
		}
		return Envelope{Subject: msg.subject, Headers: msg.headers}, nil
	}
	noValue := func(env Envelope, sampled bool) {
		var hit *NoValue
		if !strings.Contains(c.Subject, NoValueText) && strings.Contains(env.Subject, NoValueText) {
			hit = &NoValue{Part: AttribPartSubject, Text: env.Subject, Keys: partKeys(out.Parts, AttribPartSubject, "")}
		}
		for i, set := range env.Headers {
			names := make([]string, 0, len(set))
			for h := range set {
				names = append(names, h)
			}
			slices.Sort(names)
			for _, h := range names {
				if hit == nil && i < len(c.Headers) && strings.Contains(set[h], NoValueText) && !strings.Contains(c.Headers[i][h], NoValueText) {
					hit = &NoValue{Part: AttribPartHeader, Header: h, Text: set[h], Keys: partKeys(out.Parts, AttribPartHeader, h)}
				}
			}
		}
		switch {
		case hit == nil:
		case out.NoValue == nil:
			hit.Sampled = sampled
			out.NoValue = hit
		case sampled:
			out.NoValue.Sampled = true
		}
	}

	var causes []error
	for _, st := range statuses {
		env, err := render(bare, st)
		if err != nil {
			if out.Skip == nil {
				out.Skip = &RenderSkip{}
			}
			out.Skip.Bare = true
			causes = append(causes, err)
		}
		noValue(env, false)
	}
	var passing *models.Subscriber
	for i := range sample {
		failed := false
		for _, st := range statuses {
			env, err := render(sample[i], st)
			if err != nil {
				failed = true
				causes = append(causes, err)
			}
			noValue(env, true)
		}
		if failed {
			if out.Skip == nil {
				out.Skip = &RenderSkip{}
			}
			out.Skip.Failed++
		} else if passing == nil {
			passing = &sample[i]
		}
	}
	if out.Skip == nil {
		return out, nil
	}
	out.Skip.Sampled = len(sample)

	// Which attribute, when missing, makes the mail fail: take a recipient for whom it renders
	// and take out each path it reads (and each path above it: a missing parent fails a nested
	// read where the missing child prints "<no value>"), shortest first.
	if passing != nil {
		for _, p := range probePaths(append(slices.Clone(keys), guarded...)) {
			sub := *passing
			sub.Attribs = withoutPath(passing.Attribs, p)
			for _, st := range statuses {
				if _, err := render(sub, st); err != nil {
					out.Skip.Missing = p
					causes = append([]error{err}, causes...)
					break
				}
			}
			if out.Skip.Missing != nil {
				break
			}
		}
	}
	out.Skip.Cause = CauseOf(causes[0]).In(first.Campaign)
	return out, nil
}

// partKeys is the paths that one part reads without a guard.
func partKeys(parts []AttribPartReads, part, header string) [][]string {
	for _, p := range parts {
		if p.Part == part && p.Header == header {
			return p.Keys
		}
	}
	return nil
}

// probePaths is every path given and every path above them, each once, shortest first.
func probePaths(paths [][]string) [][]string {
	var all [][]string
	for _, p := range paths {
		for i := 1; i <= len(p); i++ {
			all = append(all, slices.Clone(p[:i]))
		}
	}
	all = mergePaths(nil, all)
	slices.SortStableFunc(all, func(a, b []string) int { return len(a) - len(b) })
	return all
}

// withoutPath is a copy of attribs without the value at path (the maps along it copied).
func withoutPath(attribs models.JSON, path []string) models.JSON {
	var drop func(v map[string]any, path []string) map[string]any
	drop = func(v map[string]any, path []string) map[string]any {
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = x
		}
		if len(path) == 1 {
			delete(out, path[0])
			return out
		}
		if child, ok := out[path[0]].(map[string]any); ok {
			out[path[0]] = drop(child, path[1:])
		}
		return out
	}
	return models.JSON(drop(map[string]any(attribs), path))
}

// walkNodes visits every node of a template tree.
func walkNodes(n parse.Node, f func(parse.Node)) {
	switch x := n.(type) {
	case nil:
		return
	case *parse.ListNode:
		if x == nil {
			return
		}
		for _, c := range x.Nodes {
			walkNodes(c, f)
		}
		return
	case *parse.ActionNode:
		walkNodes(x.Pipe, f)
		return
	case *parse.IfNode:
		walkNodes(x.Pipe, f)
		walkNodes(x.List, f)
		walkNodes(x.ElseList, f)
		return
	case *parse.RangeNode:
		walkNodes(x.Pipe, f)
		walkNodes(x.List, f)
		walkNodes(x.ElseList, f)
		return
	case *parse.WithNode:
		walkNodes(x.Pipe, f)
		walkNodes(x.List, f)
		walkNodes(x.ElseList, f)
		return
	case *parse.TemplateNode:
		walkNodes(x.Pipe, f)
		return
	case *parse.PipeNode:
		if x == nil {
			return
		}
		for _, c := range x.Cmds {
			walkNodes(c, f)
		}
		return
	case *parse.CommandNode:
		f(x)
		for _, a := range x.Args {
			walkNodes(a, f)
		}
		return
	case *parse.ChainNode:
		walkNodes(x.Node, f)
	}
}

// RenderError is an error of rendering one part of a campaign message (AXM, LST-127). Its text
// is the template error's.
type RenderError struct {
	Part   string
	Header string
	Err    error
}

func (e *RenderError) Error() string { return e.Err.Error() }
func (e *RenderError) Unwrap() error { return e.Err }

// RenderCause is where and why a mail could not be rendered, without the text of the error,
// which can hold a subscriber's values (a fail "…" message, a strconv error with the input).
type RenderCause struct {
	Part   string `json:"part"`
	Header string `json:"header,omitempty"`
	Line   int    `json:"line,omitempty"`
	Col    int    `json:"col,omitempty"`
	Func   string `json:"func,omitempty"`
	// tpl is the name of the template the error is in, at the node it names.
	tpl, at string
}

// In names, for an error that does not say it ("invalid value; expected string" of a value given
// to a function), the function whose argument failed, from the compiled campaign c.
func (rc RenderCause) In(c *models.Campaign) RenderCause {
	if rc.Func != "" || rc.Line == 0 || c == nil {
		return rc
	}
	var tree *parse.Tree
	switch rc.Part {
	case AttribPartSubject:
		if c.SubjectTpl != nil {
			if t := c.SubjectTpl.Lookup(rc.tpl); t != nil {
				tree = t.Tree
			}
		}
	case AttribPartBody, AttribPartTemplate:
		if c.Tpl != nil {
			if t := c.Tpl.Lookup(rc.tpl); t != nil {
				tree = t.Tree
			}
		}
	case AttribPartAltBody:
		if c.AltBodyTpl != nil {
			if t := c.AltBodyTpl.Lookup(rc.tpl); t != nil {
				tree = t.Tree
			}
		}
	case AttribPartHeader:
		for _, set := range c.HeaderTpls {
			if t := set[rc.Header]; t != nil {
				if l := t.Lookup(rc.tpl); l != nil {
					tree = l.Tree
				}
			}
		}
	}
	if tree == nil || tree.Root == nil {
		return rc
	}
	want := rc.tpl + ":" + strconv.Itoa(rc.Line) + ":" + strconv.Itoa(rc.Col)
	walkNodes(tree.Root, func(n parse.Node) {
		cmd, ok := n.(*parse.CommandNode)
		if !ok || rc.Func != "" || len(cmd.Args) < 2 {
			return
		}
		id, ok := cmd.Args[0].(*parse.IdentifierNode)
		if !ok {
			return
		}
		for _, a := range cmd.Args[1:] {
			loc, _ := tree.ErrorContext(a)
			if loc == want || rc.at != "" && a.String() == rc.at && strings.HasPrefix(loc, rc.tpl+":"+strconv.Itoa(rc.Line)+":") {
				rc.Func = id.Ident
				return
			}
		}
	})
	return rc
}

var (
	reTplPos  = regexp.MustCompile(`template: ([^:]*):(\d+):(\d+):`)
	reTplLine = regexp.MustCompile(`template: ([^:]*):(\d+):`)
	reTplAt   = regexp.MustCompile(`executing "[^"]*" at <(.*)>: `)
	reTplCall = regexp.MustCompile(`error calling ([A-Za-z_][A-Za-z0-9_]*):`)
)

// CauseOf tells where and why a render error happened, from a RenderError.
func CauseOf(err error) RenderCause {
	out := RenderCause{Part: AttribPartBody}
	var re *RenderError
	if errors.As(err, &re) {
		out.Part, out.Header = re.Part, re.Header
		err = re.Err
	}
	msg := err.Error()
	name := ""
	if m := reTplPos.FindStringSubmatch(msg); m != nil {
		name, out.tpl = m[1], m[1]
		out.Line, _ = strconv.Atoi(m[2])
		out.Col, _ = strconv.Atoi(m[3])
	} else if m := reTplLine.FindStringSubmatch(msg); m != nil {
		name, out.tpl = m[1], m[1]
		out.Line, _ = strconv.Atoi(m[2])
	}
	// The body runs inside the campaign's template: an error there is the template's.
	if out.Part == AttribPartBody && name == models.BaseTpl {
		out.Part = AttribPartTemplate
	}
	if m := reTplCall.FindStringSubmatch(msg); m != nil {
		out.Func = m[1]
	}
	if m := reTplAt.FindStringSubmatch(msg); m != nil {
		out.at = m[1]
	}
	return out
}
