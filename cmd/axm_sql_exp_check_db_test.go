package main

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// LST-110: the condition a user writes for an advanced search is checked before it runs. A
// condition that gets out of its own parentheses (TRUE) OR (TRUE), or that never ends its
// quote, comment or dollar quote, is refused with 400 by all five handlers that take it, for the
// people who may use it, before a subscriber is read, changed or exported.
// A condition that works today keeps working, and one that ends in a -- note works now too.

// chkEnv is the counting environment (admin = a user who manages all lists, member = a team
// member; both may write SQL) with t1 on the other team's list.
type chkEnv struct {
	*countEnv
	t1, dyn int
}

func newChkEnv(t *testing.T) *chkEnv {
	e := &chkEnv{countEnv: newCountEnv(t)}
	e.t1 = e.person("t1", e.bList, "confirmed")
	e.a.cfg = &Config{}
	e.a.cfg.DBBatchSize = 2
	// A dynamic list of the first team: the people of A1 who live in Seoul.
	e.get(&e.dyn, `INSERT INTO lists(uuid,name,type,optin,tags,axm_filter) VALUES(gen_random_uuid(),'Dyn','private','single',$1,
		jsonb_build_object('version',1,'base',jsonb_build_object('type','lists','lists',jsonb_build_array($2::INT)),'match','all',
		'conditions',jsonb_build_array(jsonb_build_object('key','city','op','eq','value','Seoul')))) RETURNING id`,
		pq.StringArray{"팀:가"}, e.aList)
	// The users again: the list is the team's.
	e.adminU, e.memberU = e.as(e.superAdmin), e.as(e.ua)
	return e
}

// chkKind is one of the five handlers. run answers with the status and the text of the answer
// (the CSV for the export). lists are the list IDs the request is about.
type chkKind struct {
	name  string
	reads bool // a search or an export: the answer says who it reached
	run   func(e *chkEnv, u auth.User, exp string, lists ...int) (int, string)
}

func (e *chkEnv) listQuery(lists []int) string {
	q := ""
	for _, id := range lists {
		q += fmt.Sprintf("list_id=%d&", id)
	}
	return q
}

func (e *chkEnv) export(u auth.User, target string) (int, string) {
	e.t.Helper()
	req := httptest.NewRequest("GET", target, nil)
	rec := &limitedWriter{ResponseRecorder: httptest.NewRecorder(), limit: 64 << 10}
	c := echo.New().NewContext(req, rec)
	c.Set(auth.UserHTTPCtxKey, u)
	if err := e.a.ExportSubscribers(c); err != nil {
		if he, ok := err.(*echo.HTTPError); ok {
			return he.Code, fmt.Sprint(he.Message)
		}
		return 500, err.Error()
	}
	return rec.Code, rec.Body.String()
}

func chkKinds() []chkKind {
	kinds := []chkKind{
		{"search", true, func(e *chkEnv, u auth.User, exp string, lists ...int) (int, string) {
			return e.reply(e.a.QuerySubscribers, u, "GET", "/x?"+e.listQuery(lists)+"query="+url.QueryEscape(exp), "")
		}},
		{"export", true, func(e *chkEnv, u auth.User, exp string, lists ...int) (int, string) {
			return e.export(u, "/x?"+e.listQuery(lists)+"query="+url.QueryEscape(exp))
		}},
	}
	for _, b := range bulkActions() {
		kinds = append(kinds, chkKind{b.name, false, func(e *chkEnv, u auth.User, exp string, lists ...int) (int, string) {
			body := b.body(e.countEnv, exp)
			// The request is about the lists given: put them in place of A1.
			ids := strings.TrimSuffix(fmt.Sprint(lists), "]")
			ids = strings.ReplaceAll(strings.TrimPrefix(ids, "["), " ", ",")
			body = strings.Replace(body, fmt.Sprintf(`"list_ids":[%d]`, e.aList), `"list_ids":[`+ids+`]`, 1)
			return e.reply(b.h(e.a), u, b.method, b.target, body)
		}})
	}
	return kinds
}

// who is who in an answer: the search and the export say who they reached.
func reached(body string) (s1, other bool) {
	return strings.Contains(body, "s1@"), strings.Contains(body, "t1@") || strings.Contains(body, "s6@")
}

// Conditions that work today. X is a name.
func validExps(e *chkEnv, x string) []string {
	return []string{
		"subscribers.name = '" + x + "'",
		"subscribers.name = '" + x + "';",
		"subscribers.name = $$" + x + "$$",
		"subscribers.name = $t$" + x + "$t$",
		"subscribers.name = E'" + x + "'",
		"subscribers.\"name\" = '" + x + "'",
		"/* a /* nested */ b */ subscribers.name = '" + x + "'",
		"subscribers.name = '" + x + "' -- note\n AND TRUE",
		"subscribers.name = '" + x + "' OR subscribers.name = ')'",
		"subscribers.id IN (SELECT id FROM subscribers WHERE name = '" + x + "')",
		"SELECT subscribers.name = '" + x + "'",
		fmt.Sprintf("SELECT count(*) > 0 FROM subscriber_lists sl WHERE sl.subscriber_id = subscribers.id AND sl.list_id = %d AND subscribers.name = '%s'", e.aList, x),
	}
}

func TestSQLExpCheckKeepsValid(t *testing.T) {
	e := newChkEnv(t)
	for _, k := range chkKinds() {
		for who, u := range e.users() {
			// A search and an export are read-only. A bulk action is run on a name nobody has.
			x := "nobody"
			if k.reads {
				x = "s1"
			}
			for _, lists := range [][]int{{e.aList}, {e.aList, e.bothList}, {e.dyn}} {
				before := e.state()
				for _, exp := range validExps(e, x) {
					code, body := k.run(e, u, exp, lists...)
					if code != 200 {
						t.Errorf("%s as %s lists %v %q: %d %s", k.name, who, lists, exp, code, body)
						continue
					}
					// An export of more than one list is of the people on all of them: nobody here.
					if s1, other := reached(body); k.reads && (!s1 || other) && !(k.name == "export" && len(lists) > 1) {
						t.Errorf("%s as %s lists %v %q: s1 %v, other people %v", k.name, who, lists, exp, s1, other)
					}
				}
				if e.state() != before {
					t.Errorf("%s as %s lists %v: something changed", k.name, who, lists)
				}
			}
		}
	}
}

// A condition that gets out of its parentheses, or never ends something it started.
var chkEscapes = []string{
	"TRUE) OR (TRUE",
	"subscribers.id > 0) OR subscribers.id IN (SELECT id FROM subscribers",
	"TRUE)) OR ((TRUE",
	"TRUE) UNION (SELECT TRUE",
	"SELECT TRUE) OR (TRUE",
	"TRUE OR $$",
	"TRUE OR '",
	"TRUE /* x",
}

// Conditions the check lets through because the statement itself is refused by the database:
// the answer is an error (not always 400) and nothing is read or changed.
var chkFailAnyway = []string{
	// What can follow a closing parenthesis of a WITH query.
	"SELECT TRUE), d AS (SELECT TRUE",
	"TRUE] IS NOT NULL OR ARRAY[TRUE",
}

func TestSQLExpCheckRejectsEscape(t *testing.T) {
	for _, k := range chkKinds() {
		e := newChkEnv(t)
		for who, u := range e.users() {
			for _, lists := range [][]int{{e.aList}, {e.aList, e.bothList}, {e.dyn}} {
				for _, exp := range append(slices.Clone(chkEscapes), chkFailAnyway...) {
					before, audits := e.state(), e.subAudits()
					code, body := k.run(e, u, exp, lists...)
					if code != 400 && !(code >= 400 && slices.Contains(chkFailAnyway, exp)) {
						t.Errorf("%s as %s lists %v %q: %d %.200s", k.name, who, lists, exp, code, body)
					}
					if _, other := reached(body); other {
						t.Errorf("%s as %s lists %v %q: the answer reaches people outside the lists", k.name, who, lists, exp)
					}
					if e.state() != before || e.subAudits() != audits {
						t.Errorf("%s as %s lists %v %q: something changed", k.name, who, lists, exp)
						return
					}
				}
			}
		}
	}
}

// A note at the end of the condition (the same for every handler).
func TestSQLExpTrailingNote(t *testing.T) {
	e := newChkEnv(t)
	for _, k := range chkKinds() {
		x := "nobody"
		if k.reads {
			x = "s1"
		}
		for who, u := range e.users() {
			for _, exp := range []string{"subscribers.name = '" + x + "' -- note", "subscribers.name = '" + x + "' -- note;"} {
				code, body := k.run(e, u, exp, e.aList)
				if code != 200 {
					t.Errorf("%s as %s %q: %d %.200s", k.name, who, exp, code, body)
					continue
				}
				if s1, other := reached(body); k.reads && (!s1 || other) {
					t.Errorf("%s as %s %q: s1 %v, other people %v", k.name, who, exp, s1, other)
				}
			}
		}
	}
}

// A plan of the check that fails for a reason that is not the condition's (cancelled by the
// server) refuses the request: nothing is read, changed or exported.
func TestSQLExpCheckCancelledRefusesTheRequest(t *testing.T) {
	e := newChkEnv(t)
	for _, k := range chkKinds() {
		for who, u := range e.users() {
			x := "nobody"
			if k.reads {
				x = "s1"
			}
			restore := core.WrapSQLExpExplain(func(orig func(*core.Core, string, ...any) error) func(*core.Core, string, ...any) error {
				return func(c *core.Core, stmt string, args ...any) error {
					return &pq.Error{Code: "57014", Message: "canceling statement due to user request"}
				}
			})
			before, audits := e.state(), e.subAudits()
			code, body := k.run(e, u, "subscribers.name = '"+x+"'", e.aList)
			restore()
			if code != 500 || strings.Contains(body, "s1@") {
				t.Errorf("%s as %s: %d %.200s", k.name, who, code, body)
			}
			if e.state() != before || e.subAudits() != audits {
				t.Errorf("%s as %s: something changed", k.name, who)
			}
		}
	}
}

// The check of a search plans the page the request asks for (OFFSET and LIMIT).
func TestSQLExpSearchChecksTheRequestedPage(t *testing.T) {
	e := newChkEnv(t)
	var args [][]string
	t.Cleanup(core.WrapSQLExpExplain(func(orig func(*core.Core, string, ...any) error) func(*core.Core, string, ...any) error {
		return func(c *core.Core, stmt string, a ...any) error {
			row := []string{}
			for _, v := range a {
				row = append(row, fmt.Sprint(v))
			}
			args = append(args, row)
			return orig(c, stmt, a...)
		}
	}))
	code, body := e.reply(e.a.QuerySubscribers, e.memberU, "GET",
		"/x?list_id="+itoa(e.aList)+"&page=2&per_page=2&query="+url.QueryEscape("subscribers.id > 0"), "")
	if code != 200 || strings.Count(body, "@example") != 2 {
		t.Fatalf("%d %.300s", code, body)
	}
	if len(args) == 0 || len(args[0]) != 5 || args[0][3] != "2" || args[0][4] != "2" {
		t.Fatalf("the check planned the page with %v, the search runs OFFSET 2 LIMIT 2", args)
	}
}
