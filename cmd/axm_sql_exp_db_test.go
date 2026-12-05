package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/labstack/echo/v4"
)

// LST-105 (DOL-61): a team member who may write SQL conditions used to get past the list they
// asked for with an OR in the condition. The people below are all asked for as "list A1";
// t1 is on the other team's list only, so no search or bulk action on A1 may reach t1.

const sqlExpOr = `subscribers.name = 's1' OR subscribers.name = 't1'`

// sqlExpEnv is the boundary environment (s1..s5 on A1, s6 on Both) and t1 on B1 only. The
// member and the operator may write SQL conditions.
func newSQLExpEnv(t *testing.T) (*boundaryEnv, int) {
	e := newBoundaryEnv(t)
	e.db.MustExec(`UPDATE roles SET permissions = permissions || '{subscribers:sql_query}' WHERE id = $1 OR name = 'operator'`, e.memberRole)
	e.a.cfg = &Config{}
	e.a.cfg.DBBatchSize = 2
	return e, e.person("t1", e.bList, "confirmed")
}

// target is the request URL of a search on list A1.
func (e *boundaryEnv) target(exp string) string {
	return fmt.Sprintf("/x?list_id=%d&query=%s", e.aList, url.QueryEscape(exp))
}

func (e *boundaryEnv) resultNames(raw json.RawMessage) string {
	e.t.Helper()
	var page struct {
		Results []struct{ Name string }
		Total   int
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		e.t.Fatal(err, string(raw))
	}
	names := []string{}
	for _, r := range page.Results {
		names = append(names, r.Name)
	}
	return fmt.Sprintf("%s (total %d)", strings.Join(names, ","), page.Total)
}

// A write that fails after limit bytes, so that an export that never ends comes to an end.
type limitedWriter struct {
	*httptest.ResponseRecorder
	limit int
}

func (w *limitedWriter) Write(b []byte) (int, error) {
	if w.Body.Len()+len(b) > w.limit {
		return 0, errors.New("the export did not end")
	}
	return w.ResponseRecorder.Write(b)
}

func TestSQLExpScopeHandlers(t *testing.T) {
	t.Run("a member's search", func(t *testing.T) {
		e, _ := newSQLExpEnv(t)
		ua := e.as(e.ua)
		// A plain condition first: the member may use SQL, so a refusal is not what is tested.
		code, out := e.call(e.a.QuerySubscribers, ua, "GET", e.target(`subscribers.name = 's1'`), "", "")
		if code != 200 || e.resultNames(out) != "s1 (total 1)" {
			t.Fatal(code, e.resultNames(out))
		}
		// Before: t1 (the other team's) came back as well.
		code, out = e.call(e.a.QuerySubscribers, ua, "GET", e.target(sqlExpOr), "", "")
		if code != 200 || e.resultNames(out) != "s1 (total 1)" {
			t.Fatalf("%d %s", code, e.resultNames(out))
		}
	})

	t.Run("a member's export", func(t *testing.T) {
		e, _ := newSQLExpEnv(t)
		req := httptest.NewRequest("GET", e.target(sqlExpOr), nil)
		rec := &limitedWriter{ResponseRecorder: httptest.NewRecorder(), limit: 64 << 10}
		c := echo.New().NewContext(req, rec)
		c.Set(auth.UserHTTPCtxKey, e.as(e.ua))
		if err := e.a.ExportSubscribers(c); err != nil {
			t.Fatal(err)
		}
		// Before: the same rows again and again until the writer gave up, t1 among them.
		body := rec.Body.String()
		if strings.Contains(body, "t1@") || strings.Count(body, "s1@") != 1 {
			t.Fatalf("export of %d bytes: s1 %d times, t1 in it: %v", len(body), strings.Count(body, "s1@"), strings.Contains(body, "t1@"))
		}
	})

	// An operator may change every list, so the statement itself is all that holds the action to
	// the list that was asked for: A1.
	body := func(e *boundaryEnv, extra string) string {
		return fmt.Sprintf(`{"query":%q,"list_ids":[%d]%s}`, sqlExpOr, e.aList, extra)
	}

	t.Run("an operator's delete", func(t *testing.T) {
		e, t1 := newSQLExpEnv(t)
		if code, out := e.call(e.a.DeleteSubscribersByQuery, e.as(e.admin), "POST", "/x", "", body(e, "")); code != 200 {
			t.Fatal(code, string(out))
		}
		// Only s1 is on A1 with a name in the list. Before: t1 went too.
		if got := e.names(`TRUE`); got != "s2,s3,s4,s5,s6,t1" {
			t.Fatalf("left: %s", got)
		}
		if !e.row(t1).Exists {
			t.Fatal("t1 is gone")
		}
	})

	t.Run("an operator's blocklist", func(t *testing.T) {
		e, _ := newSQLExpEnv(t)
		if code, out := e.call(e.a.BlocklistSubscribersByQuery, e.as(e.admin), "PUT", "/x", "", body(e, "")); code != 200 {
			t.Fatal(code, string(out))
		}
		if got := e.names(`status = 'blocklisted'`); got != "s1" {
			t.Fatalf("blocklisted: %s", got)
		}
	})

	t.Run("an operator's list change", func(t *testing.T) {
		e, _ := newSQLExpEnv(t)
		b := body(e, fmt.Sprintf(`,"action":"add","target_list_ids":[%d],"status":"confirmed"`, e.plainList))
		if code, out := e.call(e.a.ManageSubscriberListsByQuery, e.as(e.admin), "PUT", "/x", "", b); code != 200 {
			t.Fatal(code, string(out))
		}
		var on []string
		e.db.Select(&on, `SELECT s.name FROM subscriber_lists sl JOIN subscribers s ON s.id = sl.subscriber_id WHERE sl.list_id = $1 ORDER BY s.name`, e.plainList)
		// s3 is on Plain already (the setup). Before: t1 was added.
		if strings.Join(on, ",") != "s1,s3" {
			t.Fatalf("on Plain: %v", on)
		}
	})
}
