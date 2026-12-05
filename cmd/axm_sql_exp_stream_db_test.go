package main

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// LST-110, the export. (1) The check of the condition is made once, before the first byte of
// the CSV goes out: a refused condition answers 400 with nothing of the file, and the plans of
// the check do not grow with the number of batches. (2) A batch that fails after the CSV has
// begun breaks the connection and writes a log line: a file that is cut must not look like
// a file that is whole.

// exportServer serves the export handler the way the route does (with gzip) as a user.
func (e *chkEnv) exportServer(u auth.User) *httptest.Server {
	ec := echo.New()
	ec.GET("/export", middleware.GzipWithConfig(middleware.GzipConfig{Level: 9})(func(c echo.Context) error {
		c.Set(auth.UserHTTPCtxKey, u)
		return e.a.ExportSubscribers(c)
	}))
	srv := httptest.NewServer(ec)
	e.t.Cleanup(srv.Close)
	return srv
}

func TestSQLExpExportChecksBeforeTheFirstByte(t *testing.T) {
	e := newChkEnv(t)
	for who, u := range e.users() {
		// Refused: no byte of the file, no batch read.
		// A batch read would fail here (500), not 400.
		t.Cleanup(core.FailExportBatch(1))
		req := httptest.NewRequest("GET", "/x?list_id="+itoa(e.aList)+"&query="+url.QueryEscape("TRUE) OR (TRUE"), nil)
		rec := &limitedWriter{ResponseRecorder: httptest.NewRecorder(), limit: 64 << 10}
		c := echo.New().NewContext(req, rec)
		c.Set(auth.UserHTTPCtxKey, u)
		err := e.a.ExportSubscribers(c)
		he, ok := err.(*echo.HTTPError)
		if !ok || he.Code != 400 {
			t.Fatalf("%s: %v", who, err)
		}
		if rec.Body.Len() != 0 || c.Response().Committed || rec.Header().Get("Content-Disposition") != "" {
			t.Errorf("%s: the file was begun (%d bytes) before the refusal", who, rec.Body.Len())
		}
	}
}

// The check plans the same however many batches the export has.
func TestSQLExpExportChecksOnce(t *testing.T) {
	var plans []int
	for _, size := range []int{1, 2, 1000} {
		e := newChkEnv(t)
		e.a.cfg.DBBatchSize = size
		n := 0
		t.Cleanup(core.WrapSQLExpExplain(func(orig func(*core.Core, string, ...any) error) func(*core.Core, string, ...any) error {
			return func(c *core.Core, stmt string, args ...any) error { n++; return orig(c, stmt, args...) }
		}))
		code, body := e.export(e.memberU, "/x?list_id="+itoa(e.aList)+"&query="+url.QueryEscape("subscribers.id > 0"))
		if code != 200 || strings.Count(body, "@example") != 5 {
			t.Fatalf("batch size %d: %d, %d rows", size, code, strings.Count(body, "@example"))
		}
		plans = append(plans, n)
	}
	// The query of the export and its count, once each.
	if plans[0] != 2 || plans[1] != 2 || plans[2] != 2 {
		t.Fatalf("plans of the check by batch size 1, 2, 1000: %v", plans)
	}
}

func TestSQLExpExportAbortsWhenABatchFails(t *testing.T) {
	e := newChkEnv(t)
	var logged bytes.Buffer
	e.a.log = log.New(&logged, "", 0)
	srv := e.exportServer(e.memberU)
	get := func() (int, string, error) {
		resp, err := http.Get(srv.URL + "/export?list_id=" + itoa(e.aList))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), err
	}

	// Whole: five people, three batches of two, and the body ends the way a body ends.
	code, body, err := get()
	if code != 200 || err != nil || strings.Count(body, "@example") != 5 {
		t.Fatalf("whole export: %d, %d rows, %v", code, strings.Count(body, "@example"), err)
	}

	// The second batch fails: the first is already on its way (status 200, rows), and the
	// connection breaks. The reader gets an error, not the end of a file.
	t.Cleanup(core.FailExportBatch(2))
	code, body, err = get()
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	if err == nil {
		t.Fatalf("a cut export ended as if it were whole: %d rows %q", strings.Count(body, "@example"), body)
	}
	if n := strings.Count(body, "@example"); n > 2 {
		t.Fatalf("%d rows after the failed batch", n)
	}
	if !strings.Contains(logged.String(), "the response is aborted") {
		t.Fatalf("no log line: %q", logged.String())
	}
}
