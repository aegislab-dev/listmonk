package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
	"github.com/jmoiron/sqlx/types"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// axmExcludeListInUse is the SQLSTATE the DB raises when a list that is an exclude list of a
// dynamic list is deleted.
const axmExcludeListInUse pq.ErrorCode = "AX001"

// excludeInUseNamed is what the DB message has in front of the name of the dynamic list: the
// trigger raises: list <id> is an exclude list of the dynamic list "<name>".
const excludeInUseNamed = `of the dynamic list "`

// excludeInUseName is the name of the dynamic list in the DB message of axmExcludeListInUse.
// The name is the rest of the message without its closing quote, so a name with quotes in it
// stays whole. It is empty when the message is not of that form.
func excludeInUseName(msg string) string {
	i := strings.Index(msg, excludeInUseNamed)
	if i < 0 {
		return ""
	}
	name := msg[i+len(excludeInUseNamed):]
	return strings.TrimSuffix(name, `"`)
}

// excludeInUseErr is the 400 for the delete of a list that a dynamic list excludes people of,
// in the language of the instance. The DB message is English and is not shown.
func (c *Core) excludeInUseErr(pe *pq.Error) error {
	if name := excludeInUseName(pe.Message); name != "" {
		return echo.NewHTTPError(http.StatusBadRequest, c.i18n.Ts("lists.dynamic.excludeInUse", "name", name))
	}
	return echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("lists.dynamic.excludeInUseAny"))
}

// DynamicFilter is a versioned data format, never an SQL expression.
type DynamicFilter struct {
	Version int         `json:"version"`
	Base    DynamicBase `json:"base"`
	Match   string      `json:"match"`
	// Exclude is only in version 2 rules.
	Exclude    *DynamicExclude    `json:"exclude,omitempty"`
	Conditions []DynamicCondition `json:"conditions"`
	// Pick is the size limit (LST-101): the list keeps a random pick of N of the people the
	// rule matches. The rule functions in the DB read only version, base, match, exclude and
	// conditions, so this key changes nothing they return.
	Pick *DynamicPick `json:"pick,omitempty"`
}

// DynamicExclude names the ordinary lists whose subscribers a rule leaves out, whatever
// the status of their subscription.
type DynamicExclude struct {
	Lists []int `json:"lists"`
}
type DynamicBase struct {
	Type  string `json:"type"`
	Lists []int  `json:"lists,omitempty"`
}
type DynamicCondition struct {
	Key   string  `json:"key"`
	Op    string  `json:"op"`
	Value *string `json:"value,omitempty"`
	// Value2 is the exclusive upper bound of "between".
	Value2 *string `json:"value2,omitempty"`
	// Values are the choices of "in" and "not_in" (axm.30).
	Values []string `json:"values,omitempty"`
}

// The same two patterns as the axm_to_number() DB function: a plain decimal with an optional
// two-digit exponent, or a decimal with thousands commas in groups of three.
var (
	dynamicPlainNumber   = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]{1,2})?$`)
	dynamicGroupedNumber = regexp.MustCompile(`^[+-]?[0-9]{1,3}(,[0-9]{3})+(\.[0-9]*)?$`)
)

// parseDynamicNumber reads a condition value by the rule the DB applies to attribute values
// and returns it as a plain decimal such as "100000" or "-0.5".
func parseDynamicNumber(s string) (string, *big.Rat, bool) {
	s = strings.Trim(s, " \t\n\r")
	if len(s) > 64 {
		return "", nil, false
	}
	if dynamicGroupedNumber.MatchString(s) {
		s = strings.ReplaceAll(s, ",", "")
	} else if !dynamicPlainNumber.MatchString(s) {
		return "", nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", nil, false
	}
	if r.IsInt() {
		return r.Num().String(), r, true
	}
	// 64 digits and a two-digit exponent leave at most 163 decimals, so this is exact.
	return strings.TrimRight(r.FloatString(170), "0"), r, true
}

func dynamicNumericOp(op string) bool {
	switch op {
	case "gte", "gt", "lte", "lt", "between":
		return true
	}
	return false
}

// ValidateDynamicFilter rejects unknown fields and normalizes the persisted format.
func ValidateDynamicFilter(raw []byte) (DynamicFilter, error) {
	var f DynamicFilter
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return f, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return f, fmt.Errorf("invalid trailing JSON")
	}
	if f.Version != 1 && f.Version != 2 {
		return f, fmt.Errorf("unsupported filter version")
	}
	if f.Version == 1 && f.Exclude != nil {
		return f, fmt.Errorf("exclude lists need filter version 2")
	}
	if f.Match != "all" && f.Match != "any" {
		return f, fmt.Errorf("invalid match")
	}
	if f.Pick != nil {
		if f.Pick.N < 1 || f.Pick.N > DynamicPickMax {
			return f, fmt.Errorf("the people limit must be 1–%d", DynamicPickMax)
		}
		if f.Pick.Seed < 0 || f.Pick.Matched < 0 || f.Pick.Picked < 0 {
			return f, fmt.Errorf("invalid pick")
		}
	}
	switch f.Base.Type {
	case "all":
		if len(f.Base.Lists) != 0 {
			return f, fmt.Errorf("all base cannot specify lists")
		}
	case "lists":
		if len(f.Base.Lists) < 1 || len(f.Base.Lists) > 20 {
			return f, fmt.Errorf("select 1–20 base lists")
		}
		seen := map[int]bool{}
		ids := []int{}
		for _, id := range f.Base.Lists {
			if id < 1 || int64(id) > 2147483647 {
				return f, fmt.Errorf("invalid base list ID")
			}
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
		f.Base.Lists = ids
	default:
		return f, fmt.Errorf("invalid base type")
	}
	if f.Version == 1 {
		if err := validateDynamicConditions(f.Conditions); err != nil {
			return f, err
		}
		return f, nil
	}
	// Version 2: conditions may be none when exclude lists are given, and "conditions" is
	// always a JSON array so the DB can tell "none" from "missing".
	var exclude []int
	if f.Exclude != nil {
		var err error
		if exclude, err = normalizeExcludeLists(f.Exclude.Lists); err != nil {
			return f, err
		}
	}
	if len(f.Conditions) == 0 {
		if len(exclude) == 0 {
			return f, fmt.Errorf("provide conditions or exclude lists")
		}
		f.Conditions = []DynamicCondition{}
	} else if err := validateDynamicConditions(f.Conditions); err != nil {
		return f, err
	}
	if exclude == nil {
		exclude = []int{}
	}
	f.Exclude = &DynamicExclude{Lists: exclude}
	return f, nil
}

// normalizeExcludeLists checks a version 2 rule's exclude lists and removes duplicates.
func normalizeExcludeLists(in []int) ([]int, error) {
	if len(in) > 20 {
		return nil, fmt.Errorf("select at most 20 exclude lists")
	}
	seen := map[int]bool{}
	ids := []int{}
	for _, id := range in {
		if id < 1 || int64(id) > 2147483647 {
			return nil, fmt.Errorf("invalid exclude list ID")
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return ids, nil
}

// ExcludeLists returns the exclude lists of a rule, none for version 1.
func (f DynamicFilter) ExcludeLists() []int {
	if f.Exclude == nil {
		return nil
	}
	return f.Exclude.Lists
}

// validateDynamicConditions checks and normalizes conditions in place. Saved dynamic lists and
// the subscribers table filter share it, so both accept exactly the same conditions.
func validateDynamicConditions(conds []DynamicCondition) error {
	if len(conds) < 1 || len(conds) > 20 {
		return fmt.Errorf("provide 1–20 conditions")
	}
	for i := range conds {
		c := &conds[i]
		c.Key = strings.TrimSpace(c.Key)
		if utf8.RuneCountInString(c.Key) < 1 || utf8.RuneCountInString(c.Key) > 64 || strings.IndexFunc(c.Key, unicode.IsControl) >= 0 {
			return fmt.Errorf("invalid attribute key")
		}
		if c.Value2 != nil && c.Op != "between" {
			return fmt.Errorf("only between takes a second value")
		}
		if c.Values != nil && c.Op != "in" && c.Op != "not_in" {
			return fmt.Errorf("only in and not_in take values")
		}
		switch c.Op {
		case "empty":
			if c.Value != nil {
				return fmt.Errorf("empty condition must not specify a value")
			}
		case "in", "not_in":
			if c.Value != nil || len(c.Values) < 1 || len(c.Values) > 50 {
				return fmt.Errorf("condition requires 1 to 50 values")
			}
			seen := map[string]bool{}
			vals := c.Values[:0]
			for _, raw := range c.Values {
				v := strings.TrimSpace(raw)
				if utf8.RuneCountInString(v) < 1 || utf8.RuneCountInString(v) > 200 || strings.ContainsRune(v, 0) {
					return fmt.Errorf("invalid condition value")
				}
				if !seen[v] {
					seen[v] = true
					vals = append(vals, v)
				}
			}
			c.Values = vals
		case "eq", "ne", "contains", "has":
			if c.Value == nil {
				return fmt.Errorf("condition requires a value")
			}
			v := strings.TrimSpace(*c.Value)
			if utf8.RuneCountInString(v) < 1 || utf8.RuneCountInString(v) > 200 || strings.ContainsRune(v, 0) {
				return fmt.Errorf("invalid condition value")
			}
			c.Value = &v
		case "gte", "gt", "lte", "lt", "between":
			if c.Value == nil {
				return fmt.Errorf("condition requires a value")
			}
			v, low, ok := parseDynamicNumber(strings.TrimSpace(*c.Value))
			if !ok {
				return fmt.Errorf("condition value must be a number")
			}
			c.Value = &v
			if c.Op != "between" {
				break
			}
			if c.Value2 == nil {
				return fmt.Errorf("between requires two values")
			}
			v2, high, ok := parseDynamicNumber(strings.TrimSpace(*c.Value2))
			if !ok {
				return fmt.Errorf("condition value must be a number")
			}
			if low.Cmp(high) >= 0 {
				return fmt.Errorf("between requires the first value to be smaller")
			}
			c.Value2 = &v2
		default:
			return fmt.Errorf("invalid condition operator")
		}
	}
	return nil
}

// ValidateDynamicBase checks live list existence and rejects nested dynamic lists, as base
// lists and as exclude lists.
func (c *Core) ValidateDynamicBase(f DynamicFilter) error {
	exclude := f.ExcludeLists()
	if f.Base.Type == "all" && len(exclude) == 0 {
		return nil
	}
	ids := append(append([]int{}, f.Base.Lists...), exclude...)
	lists, err := c.GetLists("", "", false, ids)
	if err != nil {
		return err
	}
	byID := map[int]models.List{}
	for _, l := range lists {
		byID[l.ID] = l
	}
	for _, id := range f.Base.Lists {
		l, ok := byID[id]
		if !ok {
			return echo.NewHTTPError(http.StatusBadRequest, "Unknown base list")
		}
		if l.AxmFilter != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "Dynamic lists cannot be base lists")
		}
	}
	for _, id := range exclude {
		l, ok := byID[id]
		if !ok {
			return echo.NewHTTPError(http.StatusBadRequest, "Unknown exclude list")
		}
		if l.AxmFilter != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "Dynamic lists cannot be exclude lists")
		}
	}
	return nil
}

func (c *Core) DynamicListIDs(ids []int) ([]int, error) {
	out := []int{}
	if len(ids) == 0 {
		return out, nil
	}
	err := c.q.AxmGetDynamicListIDs.Select(&out, pq.Array(ids))
	return out, err
}

// notNumberFilter returns a filter over the same base that matches subscribers whose value
// for a numeric condition is present but is not a number, or nil without numeric conditions.
// Its operator exists only in the DB function and is never accepted in a saved filter.
func (f DynamicFilter) notNumberFilter() *DynamicFilter {
	out := DynamicFilter{Version: 1, Base: f.Base, Match: "any"}
	seen := map[string]bool{}
	for _, c := range f.Conditions {
		if dynamicNumericOp(c.Op) && !seen[c.Key] {
			seen[c.Key] = true
			out.Conditions = append(out.Conditions, DynamicCondition{Key: c.Key, Op: "not_number"})
		}
	}
	if len(out.Conditions) == 0 {
		return nil
	}
	return &out
}

// DynamicPreview shows how a filter selects subscribers before it is saved.
type DynamicPreview struct {
	// Count is the people the list would have: with a size limit, the pick.
	Count int `json:"count"`
	// NotNumber counts subscribers of the base that number conditions skip because their
	// value is present but is not a number.
	NotNumber int             `json:"not_number"`
	Excluded  DynamicExcluded `json:"excluded"`
	// Sample is nil when the caller may not read subscribers.
	Sample []DynamicSample `json:"sample"`

	// With a size limit (LST-101): the people the rule matches, how many are picked, the seed
	// and fingerprint of this pick (to send back with the save), or the state of the pick a
	// saved list already has.
	Matched     int               `json:"matched,omitempty"`
	Picked      int               `json:"picked,omitempty"`
	Seed        int64             `json:"seed,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	PickState   *DynamicPickState `json:"pick_state,omitempty"`
}

// DynamicExcluded counts subscribers the conditions match but the list leaves out.
type DynamicExcluded struct {
	Blocklisted  int `db:"blocklisted" json:"blocklisted"`
	Unsubscribed int `db:"unsubscribed" json:"unsubscribed"`
	OptedOut     int `db:"opted_out" json:"opted_out"`
	// ExcludeList counts those who are on one of the rule's exclude lists.
	ExcludeList int `db:"exclude_list" json:"exclude_list"`
}

// DynamicSample is a member with only the attributes the conditions use.
type DynamicSample struct {
	ID      int                        `json:"id"`
	Email   string                     `json:"email"`
	Name    string                     `json:"name"`
	Attribs map[string]json.RawMessage `json:"attribs"`
}

// PreviewDynamicFilter counts the members of a filter, explains the excluded ones and, when
// sampleSize is positive, returns the first members by ID. Every number goes through
// axm_filter_match(), so the preview follows the rule that list counts and campaigns use.
func (c *Core) PreviewDynamicFilter(f DynamicFilter, listID, sampleSize int) (DynamicPreview, error) {
	return c.previewDynamic(f, listID, sampleSize, 0)
}

// previewDynamic is PreviewDynamicFilter; a positive seed draws the pick of f.Pick with it
// (the matched count then comes from the draw, which scans the rule once).
func (c *Core) previewDynamic(f DynamicFilter, listID, sampleSize int, seed int64) (DynamicPreview, error) {
	var (
		out DynamicPreview
		id  any
	)
	if listID > 0 {
		id = listID
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return out, err
	}
	type previewJob func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error
	jobs := []previewJob{
		func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error {
			return use(c.q.AxmPreviewDynamicExcluded).GetContext(ctx, &out.Excluded, string(raw), id)
		},
	}
	if seed > 0 && f.Pick != nil {
		jobs = append(jobs, func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error {
			return c.previewPick(ctx, use, f, string(raw), id, seed, sampleSize, &out)
		})
	} else {
		jobs = append(jobs, func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error {
			return use(c.q.AxmPreviewDynamicFilter).GetContext(ctx, &out.Count, string(raw), id)
		})
	}
	if nf := f.notNumberFilter(); nf != nil {
		jobs = append(jobs, func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error {
			raw, err := json.Marshal(nf)
			if err != nil {
				return err
			}
			return use(c.q.AxmPreviewDynamicFilter).GetContext(ctx, &out.NotNumber, string(raw), id)
		})
	}
	if sampleSize > 0 && seed == 0 {
		jobs = append(jobs, func(ctx context.Context, use func(*sqlx.Stmt) *sqlx.Stmt) error {
			var rows []dynamicSampleRow
			if err := use(c.q.AxmPreviewDynamicSample).SelectContext(ctx, &rows, string(raw), id, sampleSize); err != nil {
				return err
			}
			out.Sample = shapeDynamicSample(rows, f)
			return nil
		})
	}
	// The queries are independent reads; each job writes its own field.
	errs := make(chan error, len(jobs))
	for _, job := range jobs {
		go func() { errs <- c.runPreviewJob(job) }()
	}
	for range jobs {
		if e := <-errs; e != nil && err == nil {
			err = e
		}
	}
	if err != nil {
		err = &DynamicPreviewError{Reason: classifyPreviewError(err), Err: err}
	}
	return out, err
}

func dynamicListQuery(ids, dynamicIDs []int, query string) ([]int, string) {
	if len(dynamicIDs) == 0 {
		return ids, query
	}
	query = sanitizeSQLExp(query)
	dyn := map[int]bool{}
	parts := []string{}
	for _, id := range dynamicIDs {
		dyn[id] = true
		parts = append(parts, "subscribers.id IN (SELECT subscriber_id FROM axm_dynamic_list_members("+strconv.Itoa(id)+"))")
	}
	regular := []string{}
	for _, id := range ids {
		if !dyn[id] {
			regular = append(regular, strconv.Itoa(id))
		}
	}
	if len(regular) > 0 {
		parts = append(parts, "EXISTS (SELECT 1 FROM subscriber_lists axm_sl WHERE axm_sl.subscriber_id = subscribers.id AND axm_sl.list_id IN ("+strings.Join(regular, ",")+"))")
	}
	if query == "" {
		query = "TRUE"
	}
	return []int{}, "(" + query + "\n) AND (" + strings.Join(parts, " OR ") + ")"
}

// Only validated DB IDs enter the generated expression. Attribute keys/values stay in JSONB.
func (c *Core) resolveDynamicListQuery(ids []int, subStatus, query string) ([]int, string, error) {
	if subStatus != "" || len(ids) == 0 {
		return ids, query, nil
	}
	dynamicIDs, err := c.DynamicListIDs(ids)
	if err != nil {
		return nil, "", err
	}
	ids, query = dynamicListQuery(ids, dynamicIDs, query)
	return ids, query, nil
}

func (c *Core) dynamicListCounts(lists []models.List) error {
	ids := []int{}
	for _, l := range lists {
		if l.AxmFilter != nil {
			ids = append(ids, l.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var counts []struct {
		ID    int `db:"id"`
		Count int `db:"count"`
	}
	if err := c.q.AxmDynamicListCounts.Select(&counts, pq.Array(ids)); err != nil {
		return err
	}
	byID := map[int]int{}
	for _, r := range counts {
		byID[r.ID] = r.Count
	}
	for i := range lists {
		if lists[i].AxmFilter != nil {
			lists[i].SubscriberCount = byID[lists[i].ID]
		}
	}
	return nil
}

func normalizeDynamicList(l *models.List) error {
	if l.AxmFilter == nil {
		return nil
	}
	f, err := ValidateDynamicFilter(*l.AxmFilter)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	raw, _ := json.Marshal(f)
	j := types.JSONText(raw)
	l.AxmFilter = &j
	l.Type = models.ListTypePrivate
	l.Optin = models.ListOptinSingle
	return nil
}
