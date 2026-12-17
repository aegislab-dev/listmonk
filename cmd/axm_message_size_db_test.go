package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/internal/messenger/email"
	"github.com/knadh/listmonk/internal/subimporter"
	"github.com/knadh/listmonk/internal/testutil/fakesmtp"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// LST-126: the attachments of a campaign mail, base64 encoded, with the body and the headers, must
// fit in what SES takes for one mail (40 MB). A campaign whose mail is larger is refused before it
// is sent: every mail of it would bounce with 554 and the campaign would end "finished, sent 0".

// sizeBlobStore is a media store whose every file is size bytes long. reads counts the files read.
type sizeBlobStore struct {
	size  int
	reads atomic.Int64
	// missing are the URLs of files that cannot be read.
	missing map[string]bool
}

func (s *sizeBlobStore) Put(string, string, io.ReadSeeker) (string, error) { return "", nil }
func (s *sizeBlobStore) Delete(string) error                              { return nil }
func (s *sizeBlobStore) GetURL(name string) string                        { return "mem://" + name }
func (s *sizeBlobStore) GetBlob(url string) ([]byte, error) {
	if s.missing[url] {
		return nil, os.ErrNotExist
	}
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
	limit   int64
	scan    bool
	closed  map[*manager.Manager]bool
}

// closeManager closes a manager once.
func (e *sizeEnv) closeManager(m *manager.Manager) {
	if m == nil || e.closed[m] {
		return
	}
	if e.closed == nil {
		e.closed = map[*manager.Manager]bool{}
	}
	e.closed[m] = true
	m.Close()
}

// newManager starts a manager (the app's, after a restart) that sends with the SMTP messenger,
// with a size limit (0: the default). The previous one is closed.
func (e *sizeEnv) newManager(limit int64) *manager.Manager {
	e.t.Helper()
	e.closeManager(e.a.manager)
	m := e.startManagerWith(e.store, e.emailer, io.Discard, func(c *manager.Config) {
		c.ScanCampaigns = e.scan
		c.MaxMessageBytes = limit
		c.UnsubHeader = true
	})
	e.t.Cleanup(func() { e.closeManager(m) })
	return m
}

func newSizeEnv(t *testing.T, scan bool) *sizeEnv { return newSizeEnvWith(t, scan, 4_900_000, 0) }

// newSizeEnvWith is newSizeEnv with files of blob bytes and a size limit (0: the default).
func newSizeEnvWith(t *testing.T, scan bool, blob int, limit int64) *sizeEnv {
	t.Helper()
	e := &sizeEnv{teamsEnv: newPreflightAppScan(t, false), blobs: &sizeBlobStore{size: blob}, limit: limit}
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
	e.scan = scan
	e.a.manager = e.newManager(e.limit)
	e.a.core.SetSizeJudge(e.a.judgeSize)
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
}


// do runs a handler as user and returns the HTTP code, the "data" of the answer and the message
// of an error answer.
func (e *sizeEnv) do(h echo.HandlerFunc, user auth.User, method string, id int, body string) (int, json.RawMessage, string) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/", bytes.NewBufferString(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set(auth.UserHTTPCtxKey, user)
	c.Set("id", id)
	if err := h(c); err != nil {
		if he, ok := err.(*echo.HTTPError); ok {
			return he.Code, nil, fmt.Sprint(he.Message)
		}
		if err == auth.ErrPermDenied {
			return http.StatusForbidden, nil, ""
		}
		e.t.Fatal(err)
	}
	var out struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatalf("%v: %s", err, rec.Body.String())
	}
	return rec.Code, out.Data, ""
}

// editorSize asks for the size of the campaign's mail as the editor does.
func (e *sizeEnv) editorSize(user auth.User, id int, body string) sizeView {
	e.t.Helper()
	code, data, msg := e.do(e.a.CheckCampaignMessageSize, user, http.MethodPost, id, body)
	if code != http.StatusOK {
		e.t.Fatalf("message-size: HTTP %d %s", code, msg)
	}
	var v sizeView
	if err := json.Unmarshal(data, &v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

// preflight reads the pre-send window's answer.
type sizePreflight struct {
	CurrentSize   *sizeView      `json:"current_size"`
	SizeError     string         `json:"size_error"`
	LastSizeBlock *sizeBlockView `json:"last_size_block"`
	Checks        []struct {
		Key, Level string
	} `json:"checks"`
}

func (e *sizeEnv) preflight(user auth.User, id int) sizePreflight {
	e.t.Helper()
	var out sizePreflight
	if err := json.Unmarshal(pfRead(e.t, e.teamsEnv, user, fmt.Sprintf("/api/campaigns/%d/preflight", id), strconv.Itoa(id)), &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (p sizePreflight) level(key string) string {
	for _, c := range p.Checks {
		if c.Key == key {
			return c.Level
		}
	}
	return ""
}

// lastBlock reads last_size_block of GET /api/campaigns/:id as user (nil: none); code is the HTTP
// code of the read.
func (e *sizeEnv) lastBlock(user auth.User, id int) (*sizeBlockView, int) {
	e.t.Helper()
	code, data, _ := e.do(e.a.GetCampaign, user, http.MethodGet, id, "")
	if code != http.StatusOK {
		return nil, code
	}
	var out struct {
		LastSizeBlock *sizeBlockView `json:"last_size_block"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		e.t.Fatal(err)
	}
	return out.LastSizeBlock, code
}

// sizeAudit is the system rows the sender wrote for campaign id's size, oldest first.
type sizeAuditRow struct {
	Action string
	Detail map[string]any
}

func (e *sizeEnv) sizeAudit(id int) []sizeAuditRow {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT action, detail FROM axm_audit_log WHERE target_type='campaign' AND target_id=$1
		AND user_type='system' AND detail->>'reason'='message_size_exceeded' ORDER BY id`, id)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []sizeAuditRow
	for rows.Next() {
		var r sizeAuditRow
		var raw []byte
		if err := rows.Scan(&r.Action, &raw); err != nil {
			e.t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &r.Detail); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// mailsTo counts the mails the SMTP server received for an address.
func (e *sizeEnv) mailsTo(addr string) int {
	n := 0
	for _, m := range e.fake.Mails() {
		if strings.Contains(m, "To: <"+addr+">") || strings.Contains(m, "To: "+addr+"\r\n") {
			n++
		}
	}
	return n
}

func (e *sizeEnv) email(sub int) string {
	e.t.Helper()
	var s string
	e.get(&s, `SELECT email FROM subscribers WHERE id=$1`, sub)
	return s
}

const sizePersonalBody = `<p>{{ index .Subscriber.Attribs.offers 0 }}</p><a href="{{ UnsubscribeURL }}">x</a>`

// The refusal is the same in the editor, the pre-send window and the API that starts or schedules
// the campaign, also when the example subscriber the checks render for lacks an attribute the
// body needs (the body is then counted as written: the files alone are over).
func TestMessageSizeSameRefusalEverywhere(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	for _, body := range []string{"", sizePersonalBody} {
		id := e.sizeDraft(6)
		if body != "" {
			e.db.MustExec(`UPDATE campaigns SET body=$2 WHERE id=$1`, id, body)
		}

		ed := e.editorSize(ua, id, `{}`)
		if !ed.Applies || !ed.Exceeded || ed.Message == "" || ed.LimitBytes != manager.DefaultMaxMessageBytes {
			t.Fatalf("editor: %+v", ed)
		}
		if ed.EstimatedBytes < 6*email.EncodedSize(4_900_000) {
			t.Fatalf("editor: %d bytes, less than the files", ed.EstimatedBytes)
		}
		want := "첨부를 포함한 예상 메일 크기가 " + mbText(ed.EstimatedBytes, 1) + "로 한도 38.0MB를 넘습니다. 첨부를 줄여 주세요."
		if ed.Message != want {
			t.Fatalf("editor message %q, want %q", ed.Message, want)
		}

		pf := e.preflight(ua, id)
		if pf.CurrentSize == nil || *pf.CurrentSize != ed || pf.level("size.exceeded") != "block" || pf.LastSizeBlock != nil {
			t.Fatalf("preflight: %+v (editor %+v)", pf, ed)
		}

		code, msg := e.statusAPI(ua, id, `{"status":"running"}`)
		if code != http.StatusBadRequest || msg != ed.Message {
			t.Fatalf("start: HTTP %d %q, want 400 %q", code, msg, ed.Message)
		}
		e.db.MustExec(`UPDATE campaigns SET send_at=NOW()+INTERVAL '1 day' WHERE id=$1`, id)
		code, msg = e.statusAPI(ua, id, `{"status":"scheduled"}`)
		if code != http.StatusBadRequest || msg != ed.Message {
			t.Fatalf("schedule: HTTP %d %q, want 400 %q", code, msg, ed.Message)
		}
		if st := e.status(id); st != "draft" {
			t.Fatalf("status %s", st)
		}
		// No start or schedule row on the audit log, and nothing the sender recorded.
		var n int
		e.get(&n, `SELECT COUNT(*) FROM axm_audit_log WHERE target_type='campaign' AND target_id=$1`, id)
		if n != 0 {
			t.Fatalf("%d audit rows", n)
		}

		// The editor's unsaved files: one file is under, and the window then has no size line.
		var first int
		e.get(&first, `SELECT media_id FROM campaign_media WHERE campaign_id=$1 ORDER BY media_id LIMIT 1`, id)
		if v := e.editorSize(ua, id, fmt.Sprintf(`{"media":[%d]}`, first)); v.Exceeded || v.Message != "" || v.EstimatedBytes >= ed.EstimatedBytes {
			t.Fatalf("one file: %+v", v)
		}
	}
	if len(e.fake.Mails()) != 0 {
		t.Fatalf("%d mails", len(e.fake.Mails()))
	}
}

// The limit is a size in bytes: a mail of exactly the limit is sent, one byte more is refused.
func TestMessageSizeLimitBoundary(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(5)
	est := e.editorSize(ua, id, `{}`).EstimatedBytes

	e.a.manager = e.newManager(est - 1)
	ed := e.editorSize(ua, id, `{}`)
	if !ed.Exceeded || ed.EstimatedBytes != est || ed.LimitBytes != est-1 {
		t.Fatalf("limit-1: %+v", ed)
	}
	// One byte over still reads as over: more decimals than the limit's 38.0MB.
	if code, msg := e.statusAPI(ua, id, `{"status":"running"}`); code != http.StatusBadRequest || msg != ed.Message ||
		!strings.Contains(msg, mbText(est, 6)+"로 한도 "+mbText(est-1, 6)+"를") {
		t.Fatalf("limit-1: HTTP %d %q", code, msg)
	}

	e.a.manager = e.newManager(est)
	if ed := e.editorSize(ua, id, `{}`); ed.Exceeded || ed.EstimatedBytes != est {
		t.Fatalf("limit: %+v", ed)
	}
	if code, msg := e.statusAPI(ua, id, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("limit: HTTP %d %q", code, msg)
	}
}

// A scheduled campaign whose files change after it was scheduled is stopped by the sender before
// it starts: one that never started goes back to a draft, one that had started to paused. Neither
// sends anything at any later scan, nor after a restart; the sender records why, and the campaign
// shows it. A campaign due at the same time that is under the limit is sent once.
func TestMessageSizeScheduledRunBlocked(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	fresh, started, small := e.sizeDraft(5), e.sizeDraft(5), e.sizeDraft(1)
	for _, id := range []int{fresh, started, small} {
		e.db.MustExec(`UPDATE campaigns SET send_at=NOW()+INTERVAL '1 hour' WHERE id=$1`, id)
		if code, msg := e.statusAPI(ua, id, `{"status":"scheduled"}`); code != http.StatusOK {
			t.Fatalf("schedule %d: HTTP %d %s", id, code, msg)
		}
	}
	// After scheduling: a sixth file, and it is due.
	for _, id := range []int{fresh, started} {
		var mid int
		e.get(&mid, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem','late.pdf','application/pdf','','{}') RETURNING id`)
		e.db.MustExec(`INSERT INTO campaign_media(campaign_id,media_id,filename) VALUES($1,$2,'late.pdf')`, id, mid)
	}
	e.db.MustExec(`UPDATE campaigns SET started_at=NOW()-INTERVAL '1 day' WHERE id=$1`, started)
	e.db.MustExec(`UPDATE campaigns SET send_at=NOW()-INTERVAL '1 second' WHERE id = ANY($1)`, pq.Array([]int{fresh, started, small}))

	e.scan = true
	e.a.manager = e.newManager(0)
	waitFor(t, "the small campaign", func() bool { return e.status(small) == "finished" })
	waitFor(t, "the blocked campaigns", func() bool { return e.status(fresh) == "draft" && e.status(started) == "paused" })
	time.Sleep(200 * time.Millisecond) // several more scans
	// A restart reads them again.
	e.a.manager = e.newManager(0)
	time.Sleep(200 * time.Millisecond)

	if n := len(e.fake.Mails()); n != 1 {
		t.Fatalf("%d mails, want the small campaign's one", n)
	}
	if e.status(fresh) != "draft" || e.status(started) != "paused" {
		t.Fatalf("statuses %s %s", e.status(fresh), e.status(started))
	}
	var startedAt *time.Time
	e.get(&startedAt, `SELECT started_at FROM campaigns WHERE id=$1`, fresh)
	if startedAt != nil {
		t.Fatalf("the draft keeps started_at %v", startedAt)
	}
	for id, action := range map[int]string{fresh: "campaign.unschedule", started: "campaign.pause"} {
		rows := e.sizeAudit(id)
		if len(rows) != 1 || rows[0].Action != action || rows[0].Detail["phase"] != "before_send" ||
			int64(rows[0].Detail["limit_bytes"].(float64)) != manager.DefaultMaxMessageBytes ||
			int64(rows[0].Detail["estimated_bytes"].(float64)) <= manager.DefaultMaxMessageBytes {
			t.Fatalf("campaign %d: audit %+v", id, rows)
		}
		// Only these, nothing about recipients, files or content.
		if len(rows[0].Detail) != 6 {
			t.Fatalf("campaign %d: detail %v", id, rows[0].Detail)
		}
		b, code := e.lastBlock(ua, id)
		if code != http.StatusOK || b == nil || b.Phase != "before_send" || b.LimitBytes != manager.DefaultMaxMessageBytes ||
			b.Message != e.a.sizeText(b.EstimatedBytes, b.LimitBytes) {
			t.Fatalf("campaign %d: last_size_block %+v (HTTP %d)", id, b, code)
		}
		if pf := e.preflight(ua, id); pf.LastSizeBlock == nil || *pf.LastSizeBlock != *b {
			t.Fatalf("campaign %d: preflight last_size_block %+v", id, pf.LastSizeBlock)
		}
	}
	if b, _ := e.lastBlock(ua, small); b != nil {
		t.Fatalf("small campaign: %+v", b)
	}
}

// The sender checks every message it renders. A subscriber whose personalized mail is over the
// limit stops the campaign before that mail is queued: the ones before were sent, neither that one
// nor any after it; the campaign is paused at the last one sent and the sender records why. After
// the content is made smaller a resume sends the rest, each once.
func TestMessageSizePersonalStopAndResume(t *testing.T) {
	const limit = 100_000
	e := newSizeEnvWith(t, true, 10_000, limit)
	ua, ub := e.as(e.ua), e.as(e.ub)
	// The subscriber newSizeEnv adds is not part of this.
	e.db.MustExec(`DELETE FROM subscriber_lists WHERE list_id=$1`, e.aList)
	big := strings.Repeat("가", 40_000) // 120,000 bytes
	subs := []int{
		e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"}),
		e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"}),
		e.pfSub("enabled", "", map[int]string{e.aList: "confirmed"}),
	}
	e.db.MustExec(`UPDATE subscribers SET attribs=jsonb_build_object('offers', jsonb_build_array('small')) WHERE id = ANY($1)`, pq.Array(subs))
	e.db.MustExec(`UPDATE subscribers SET attribs=jsonb_build_object('offers', jsonb_build_array($2::TEXT)) WHERE id=$1`, subs[1], big)
	id := e.sizeDraft(1)
	e.db.MustExec(`UPDATE campaigns SET body=$2 WHERE id=$1`, id, sizePersonalBody)

	// The example subscriber has no offers: the checks before the start count the body as written.
	if ed := e.editorSize(ua, id, `{}`); ed.Exceeded {
		t.Fatalf("editor: %+v", ed)
	}
	if code, msg := e.statusAPI(ua, id, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("start: HTTP %d %s", code, msg)
	}
	waitFor(t, "the pause", func() bool { return e.status(id) == "paused" })
	time.Sleep(150 * time.Millisecond)

	emails := []string{e.email(subs[0]), e.email(subs[1]), e.email(subs[2])}
	if got := []int{e.mailsTo(emails[0]), e.mailsTo(emails[1]), e.mailsTo(emails[2])}; got[0] != 1 || got[1] != 0 || got[2] != 0 {
		t.Fatalf("mails per subscriber %v, want [1 0 0]", got)
	}
	var last, sent int
	e.get(&last, `SELECT last_subscriber_id FROM campaigns WHERE id=$1`, id)
	e.get(&sent, `SELECT sent FROM campaigns WHERE id=$1`, id)
	if last != subs[0] || sent != 1 {
		t.Fatalf("checkpoint %d sent %d, want %d 1", last, sent, subs[0])
	}
	ledger := e.ids(`SELECT subscriber_id FROM axm_campaign_sends WHERE campaign_id=$1 ORDER BY subscriber_id`, id)
	wantSame(t, "send records", ledger, subs[:1])

	rows := e.sizeAudit(id)
	if len(rows) != 1 || rows[0].Action != "campaign.pause" || rows[0].Detail["phase"] != "after_personalization" {
		t.Fatalf("audit %+v", rows)
	}
	est := int64(rows[0].Detail["estimated_bytes"].(float64))
	if est <= limit || int64(rows[0].Detail["limit_bytes"].(float64)) != limit {
		t.Fatalf("audit sizes %v", rows[0].Detail)
	}

	// The campaign's sender sees it without settings or the audit log; another team cannot read it.
	b, code := e.lastBlock(ua, id)
	if code != http.StatusOK || b == nil || b.Phase != "after_personalization" || b.EstimatedBytes != est || b.LimitBytes != limit {
		t.Fatalf("last_size_block %+v (HTTP %d)", b, code)
	}
	if _, code := e.lastBlock(ub, id); code != http.StatusForbidden {
		t.Fatalf("other team: HTTP %d", code)
	}
	if code, _, _ := e.do(e.a.GetCampaignPreflight, ub, http.MethodGet, id, ""); code != http.StatusForbidden {
		t.Fatalf("other team preflight: HTTP %d", code)
	}
	// After a restart, and after the content is made smaller, the record is the same.
	e.a.manager = e.newManager(limit)
	e.db.MustExec(`UPDATE subscribers SET attribs=jsonb_build_object('offers', jsonb_build_array('small')) WHERE id=$1`, subs[1])
	if again, _ := e.lastBlock(ua, id); again == nil || *again != *b {
		t.Fatalf("after restart and shrink: %+v", again)
	}
	if pf := e.preflight(ua, id); pf.LastSizeBlock == nil || *pf.LastSizeBlock != *b || pf.level("size.exceeded") != "" {
		t.Fatalf("preflight: %+v", pf)
	}

	if code, msg := e.statusAPI(ua, id, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("resume: HTTP %d %s", code, msg)
	}
	waitFor(t, "the end", func() bool { return e.status(id) == "finished" })
	if got := []int{e.mailsTo(emails[0]), e.mailsTo(emails[1]), e.mailsTo(emails[2])}; got[0] != 1 || got[1] != 1 || got[2] != 1 {
		t.Fatalf("mails per subscriber %v, want [1 1 1]", got)
	}
	e.get(&sent, `SELECT sent FROM campaigns WHERE id=$1`, id)
	if sent != 3 {
		t.Fatalf("sent %d", sent)
	}
	// The resume made the block the past.
	if b, _ := e.lastBlock(ua, id); b != nil {
		t.Fatalf("after the resume: %+v", b)
	}
}

// A campaign paused by hand after a size block no longer shows the block; a draft keeps it
// across edits.
func TestMessageSizeBlockVisibility(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(6)
	camp, err := e.core.GetCampaign(id, "", "")
	if err != nil {
		t.Fatal(err)
	}
	st := e.newStore()
	ok, err := st.BlockCampaignForSize(manager.MessageSizeBlock{CampaignID: id, UUID: camp.UUID, Name: camp.Name,
		Phase: manager.SizePhaseBeforeSend, BlockedAt: time.Now(), Estimated: 40_231_596, Limit: 38_000_000,
		Status: "draft", From: []string{"draft"}})
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	b, _ := e.lastBlock(ua, id)
	if b == nil || b.EstimatedBytes != 40_231_596 || b.Message != "첨부를 포함한 예상 메일 크기가 40.2MB로 한도 38.0MB를 넘습니다. 첨부를 줄여 주세요." {
		t.Fatalf("%+v", b)
	}
	// An edit keeps it.
	e.db.MustExec(`UPDATE campaigns SET subject='edited', updated_at=NOW() WHERE id=$1`, id)
	e.db.MustExec(`INSERT INTO axm_audit_log(user_id,username,user_name,user_type,action,target_type,target_id,target_name)
		VALUES($1,'ua','ua','user','campaign.update','campaign',$2,'x')`, e.ua, id)
	if b, _ := e.lastBlock(ua, id); b == nil {
		t.Fatal("gone after an edit")
	}
	// A pause by hand (a later status event) makes it the past.
	e.db.MustExec(`INSERT INTO axm_audit_log(user_id,username,user_name,user_type,action,target_type,target_id,target_name)
		VALUES($1,'ua','ua','user','campaign.pause','campaign',$2,'x')`, e.ua, id)
	if b, _ := e.lastBlock(ua, id); b != nil {
		t.Fatalf("after a pause: %+v", b)
	}
	// A block of a campaign that is not in the expected status changes nothing and records nothing.
	ok, err = st.BlockCampaignForSize(manager.MessageSizeBlock{CampaignID: id, UUID: camp.UUID, Name: camp.Name,
		Phase: manager.SizePhaseBeforeSend, BlockedAt: time.Now(), Estimated: 1, Limit: 0, Status: "paused", From: []string{"running"}})
	if err != nil || ok || len(e.sizeAudit(id)) != 1 || e.status(id) != "draft" {
		t.Fatalf("a block of a cancelled or changed campaign: %v %v", ok, err)
	}
}

// A save that keeps a schedule is refused when the files it sets are over the limit, and nothing
// of it is written.
func TestMessageSizeScheduledSaveRefused(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(5)
	sendAt := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	e.db.MustExec(`UPDATE campaigns SET send_at=$2 WHERE id=$1`, id, sendAt)
	if code, msg := e.statusAPI(ua, id, `{"status":"scheduled"}`); code != http.StatusOK {
		t.Fatalf("schedule: HTTP %d %s", code, msg)
	}
	media := e.ids(`SELECT media_id FROM campaign_media WHERE campaign_id=$1 ORDER BY media_id`, id)
	var extra int
	e.get(&extra, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem','x.pdf','application/pdf','','{}') RETURNING id`)
	var body, subject string
	e.get(&body, `SELECT body FROM campaigns WHERE id=$1`, id)
	e.get(&subject, `SELECT subject FROM campaigns WHERE id=$1`, id)
	save := func(mediaIDs []int, subj string) (int, string) {
		b, _ := json.Marshal(map[string]any{
			"name": "Renamed", "subject": subj, "lists": []int{e.aList}, "type": "regular", "content_type": "html",
			"messenger": "email", "from_email": "Team <team@crevasse.ai>", "attribs": map[string]any{}, "headers": []any{},
			"body": body, "send_at": sendAt.Format(time.RFC3339), "media": mediaIDs,
		})
		code, _, msg := e.do(e.a.UpdateCampaign, ua, http.MethodPut, id, string(b))
		return code, msg
	}
	code, msg := save(append(append([]int{}, media...), extra), "new subject")
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, "첨부를 포함한 예상 메일 크기가 ") {
		t.Fatalf("save over the limit: HTTP %d %q", code, msg)
	}
	var subj string
	e.get(&subj, `SELECT subject FROM campaigns WHERE id=$1`, id)
	if after := e.ids(`SELECT media_id FROM campaign_media WHERE campaign_id=$1 ORDER BY media_id`, id); len(after) != 5 || subj != subject || e.status(id) != "scheduled" {
		t.Fatalf("written: media %v subject %q status %s", after, subj, e.status(id))
	}
	// Under the limit the same save goes through.
	if code, msg := save(media[:4], "new subject"); code != http.StatusOK {
		t.Fatalf("save under the limit: HTTP %d %q", code, msg)
	}
}

// A test send of a mail over the limit is refused as a whole: nothing is sent, nothing counts
// towards the limit of test sends, nothing is on the audit log.
func TestMessageSizeTestSendRefused(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	e.a.cfg.TestDomains = []string{testSendDomain}
	e.a.cfg.FromEmail = "Team <team@crevasse.ai>"
	e.a.urlCfg = &UrlConfig{RootURL: "https://lists.example.invalid", MessageURL: "https://lists.example.invalid/campaign/%s/%s"}
	id := e.sizeDraft(6)
	media := e.ids(`SELECT media_id FROM campaign_media WHERE campaign_id=$1 ORDER BY media_id`, id)
	var body string
	e.get(&body, `SELECT body FROM campaigns WHERE id=$1`, id)
	send := func(mediaIDs []int) (int, string) {
		b, _ := json.Marshal(map[string]any{
			"name": "시험", "subject": "s", "lists": []int{e.aList}, "from_email": "Team <team@crevasse.ai>", "messenger": "email",
			"content_type": "html", "body": body, "media": mediaIDs,
			"subscribers": []string{"a@" + testSendDomain, "b@" + testSendDomain},
		})
		code, _, msg := e.do(e.a.TestCampaign, ua, http.MethodPost, id, string(b))
		return code, msg
	}
	code, msg := send(media)
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, "첨부를 포함한 예상 메일 크기가 ") {
		t.Fatalf("over: HTTP %d %q", code, msg)
	}
	// The same text as the editor's; the size is the test message's (its recipient and subject).
	ed := e.editorSize(ua, id, `{}`)
	if want := e.a.sizeText(ed.EstimatedBytes, ed.LimitBytes); len(msg) != len(want) || msg[:20] != want[:20] {
		t.Fatalf("test send %q, editor %q", msg, ed.Message)
	}
	var n int
	e.get(&n, `SELECT COUNT(*) FROM axm_audit_log WHERE action='campaign.test'`)
	if n != 0 || len(e.fake.Mails()) != 0 {
		t.Fatalf("audit %d, mails %d", n, len(e.fake.Mails()))
	}
	if left := len(e.a.testLimiter.sent[e.ua]); left != 0 {
		t.Fatalf("%d test sends counted", left)
	}
	if code, msg := send(media[:1]); code != http.StatusOK {
		t.Fatalf("under: HTTP %d %q", code, msg)
	}
	waitFor(t, "two test mails", func() bool { return len(e.fake.Mails()) == 2 })
}

// A transactional request is checked for every recipient before anything is sent; with several
// recipients and files the rendered messages wait in a file of the request, which is removed.
func TestMessageSizeTxMessage(t *testing.T) {
	const limit = 100_000
	e := newSizeEnvWith(t, false, 10, limit)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	e.a.importer = subimporter.New(subimporter.Options{}, e.db.DB, &i18n.I18n{})
	e.a.cfg.FromEmail = "Team <team@crevasse.ai>"
	tpl := models.Template{Base: models.Base{ID: 777}, Type: models.TemplateTypeTx, Name: "tx", Subject: "{{ .Tx.Data.name }} 님",
		Body: `<p>{{ .Tx.Data.name }} / {{ .Tx.Data.n }}</p>`}
	if err := tpl.Compile(e.a.manager.GenericTemplateFuncs()); err != nil {
		t.Fatal(err)
	}
	e.a.manager.CacheTpl(tpl.ID, &tpl)

	send := func(emails []string, files ...int) (int, string) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		data, _ := json.Marshal(map[string]any{"subscriber_emails": emails, "subscriber_mode": "external", "template_id": tpl.ID,
			"data": map[string]any{"name": "하늘", "n": 12345678901}, "content_type": "html"})
		_ = w.WriteField("data", string(data))
		for i, n := range files {
			fw, _ := w.CreateFormFile("file", fmt.Sprintf("f%d.pdf", i))
			fw.Write(bytes.Repeat([]byte{'z'}, n))
		}
		w.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/tx", &buf)
		req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		if err := e.a.SendTxMessage(c); err != nil {
			if he, ok := err.(*echo.HTTPError); ok {
				return he.Code, fmt.Sprint(he.Message)
			}
			t.Fatal(err)
		}
		return rec.Code, ""
	}
	emails := []string{"one@example.com", "two@example.com", "three@example.com"}
	code, msg := send(emails, 40_000, 40_000)
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, "첨부를 포함한 예상 메일 크기가 ") || !strings.Contains(msg, "0.11MB로 한도 0.10MB를") {
		t.Fatalf("over: HTTP %d %q", code, msg)
	}
	if code, msg := send(emails, 40_000); code != http.StatusOK {
		t.Fatalf("under: HTTP %d %q", code, msg)
	}
	waitFor(t, "three mails", func() bool { return len(e.fake.Mails()) == 3 })
	time.Sleep(50 * time.Millisecond)
	for _, addr := range emails {
		if e.mailsTo(addr) != 1 {
			t.Fatalf("%s: %d mails", addr, e.mailsTo(addr))
		}
	}
	for _, m := range e.fake.Mails() {
		if !strings.Contains(m, "f0.pdf") || !strings.Contains(m, "12345678901") {
			t.Fatalf("a mail without the file or the data: %.400s", m)
		}
	}
	left, _ := os.ReadDir(tmp)
	for _, f := range left {
		if strings.HasPrefix(f.Name(), "listmonk-tx-") {
			t.Fatalf("spool file left: %s", f.Name())
		}
	}
}
