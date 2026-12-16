package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/internal/messenger/email"
	"github.com/knadh/listmonk/internal/testutil/fakesmtp"
	"github.com/knadh/smtppool/v2"
	"github.com/labstack/echo/v4"
)

// LST-126: the attachments of a campaign mail, base64 encoded, with the body and the headers, must
// fit in what SES takes for one mail (40 MB). A campaign whose mail is larger is refused before it
// is sent: every mail of it would bounce with 554 and the campaign would end "finished, sent 0".

// sizeBlobStore is a media store whose every file is size bytes long. reads counts the files read.
type sizeBlobStore struct {
	size  int
	reads atomic.Int64
}

func (s *sizeBlobStore) Put(string, string, io.ReadSeeker) (string, error) { return "", nil }
func (s *sizeBlobStore) Delete(string) error                              { return nil }
func (s *sizeBlobStore) GetURL(name string) string                        { return "mem://" + name }
func (s *sizeBlobStore) GetBlob(string) ([]byte, error) {
	s.reads.Add(1)
	return bytes.Repeat([]byte{'x'}, s.size), nil
}

// sizeEnv is the pre-send fixture (no scanning sender) with a real SMTP messenger that talks to a
// local fake SMTP server and a media store of 4,900,000-byte files.
type sizeEnv struct {
	*teamsEnv
	blobs   *sizeBlobStore
	fake    *fakesmtp.Server
	emailer *email.Emailer
}

func newSizeEnv(t *testing.T, scan bool) *sizeEnv {
	t.Helper()
	e := &sizeEnv{teamsEnv: newPreflightAppScan(t, false), blobs: &sizeBlobStore{size: 4_900_000}}
	e.store.media = e.blobs
	e.fake = fakesmtp.New(t)
	em, err := email.New("email", email.Server{
		Name: "fake", TLSType: "none", AuthProtocol: "none",
		Opt: smtppool.Opt{Host: e.fake.Host, Port: e.fake.Port, MaxConns: 2, IdleTimeout: time.Second, PoolWaitTimeout: 5 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { em.Close() })
	e.emailer = em
	e.a.messengers = []manager.Messenger{em}
	e.a.manager = e.startManagerWith(e.store, em, io.Discard, func(c *manager.Config) { c.ScanCampaigns = scan })
	e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"})
	return e
}

// sizeDraft makes a draft on list A1 with files attachments of the media store, each a different
// media item.
func (e *sizeEnv) sizeDraft(files int) int {
	e.t.Helper()
	id := e.pfCampaign("regular", "draft", e.aList)
	e.db.MustExec(`UPDATE campaigns SET body='<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>' WHERE id=$1`, id)
	for i := 0; i < files; i++ {
		var mid int
		name := fmt.Sprintf("c%d-file-%d.pdf", id, i)
		e.get(&mid, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem',$1,'application/pdf','','{}') RETURNING id`, name)
		e.db.MustExec(`INSERT INTO campaign_media(campaign_id,media_id,filename) VALUES($1,$2,$3)`, id, mid, name)
	}
	return id
}

// statusAPI changes the status of campaign id through the API as user and returns the HTTP code
// and the message of a refusal.
func (e *sizeEnv) statusAPI(user auth.User, id int, body string) (int, string) {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set(auth.UserHTTPCtxKey, user)
	c.Set("id", id)
	if err := e.a.UpdateCampaignStatus(c); err != nil {
		if he, ok := err.(*echo.HTTPError); ok {
			return he.Code, fmt.Sprint(he.Message)
		}
		e.t.Fatal(err)
	}
	return rec.Code, ""
}

func (e *sizeEnv) status(id int) string {
	e.t.Helper()
	var s string
	e.get(&s, `SELECT status::TEXT FROM campaigns WHERE id=$1`, id)
	return s
}

// Five files of 4,900,000 bytes are 33,526,330 bytes encoded and the mail starts. Six are
// 40,231,596 bytes, over SES's 40 MB alone: the start is refused (400) and the campaign stays a
// draft. Before LST-126 both started.
func TestMessageSizeStartBoundaryAPI(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	under, over := e.sizeDraft(5), e.sizeDraft(6)

	if code, msg := e.statusAPI(ua, under, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("5 files: HTTP %d %s", code, msg)
	}
	if st := e.status(under); st != "running" {
		t.Fatalf("5 files: status %s", st)
	}

	code, msg := e.statusAPI(ua, over, `{"status":"running"}`)
	t.Logf("6 files: HTTP %d %q, status %s", code, msg, e.status(over))
	if code != http.StatusBadRequest {
		t.Fatalf("6 files: HTTP %d, want 400", code)
	}
	if st := e.status(over); st != "draft" {
		t.Fatalf("6 files: status %s, want draft", st)
	}
	_ = json.Valid
	_ = strconv.Itoa
}
