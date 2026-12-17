package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/knadh/listmonk/internal/subimporter"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// LST-126 review: a save, a start and the editor count the mail as the sender sends it — the files
// the save stores, the tags it writes, the SES tenant header, a file that cannot be read — and a
// mail with no file is not refused for its size.

// sizeOmit leaves a key out of a save.
type sizeOmit struct{}

// saveSized saves campaign id through the API as user, with the stored body and the given keys
// (sizeOmit{}: the key is left out), and returns the HTTP code, the answer and the refusal.
func (e *sizeEnv) saveSized(user auth.User, id int, more map[string]any) (int, json.RawMessage, string) {
	e.t.Helper()
	var body string
	e.get(&body, `SELECT body FROM campaigns WHERE id=$1`, id)
	req := map[string]any{
		"name": "Renamed", "subject": "Subject", "lists": []int{e.aList}, "type": "regular", "content_type": "html",
		"messenger": "email", "from_email": "Team <team@crevasse.ai>", "attribs": map[string]any{}, "headers": []any{},
		"body": body,
	}
	for k, v := range more {
		if _, ok := v.(sizeOmit); ok {
			delete(req, k)
			continue
		}
		req[k] = v
	}
	b, _ := json.Marshal(req)
	return e.do(e.a.UpdateCampaign, user, http.MethodPut, id, string(b))
}

// scheduledSized is a campaign with files files, scheduled for tomorrow through the API.
func (e *sizeEnv) scheduledSized(user auth.User, files int) (int, string) {
	e.t.Helper()
	id := e.sizeDraft(files)
	sendAt := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	e.db.MustExec(`UPDATE campaigns SET send_at=$2 WHERE id=$1`, id, sendAt)
	if code, msg := e.statusAPI(user, id, `{"status":"scheduled"}`); code != http.StatusOK {
		e.t.Fatalf("schedule: HTTP %d %s", code, msg)
	}
	return id, sendAt.Format(time.RFC3339)
}

func (e *sizeEnv) mediaOf(id int) []int {
	e.t.Helper()
	return e.ids(`SELECT media_id FROM campaign_media WHERE campaign_id=$1 ORDER BY media_id`, id)
}

const sizeRefusedPrefix = "첨부를 포함한 예상 메일 크기가 "

// A save is checked with the files it stores: without "media" the stored ones stay, a file given
// twice is stored once, a deleted one (null) is not stored.
func TestMessageSizeSaveCountsStoredFiles(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id, sendAt := e.scheduledSized(ua, 5)
	media := e.mediaOf(id)

	// No "media": the five files stay, and a long alt body takes the mail over the limit.
	alt := strings.Repeat("가", 510_000)
	code, _, msg := e.saveSized(ua, id, map[string]any{"send_at": sendAt, "altbody": alt, "media": sizeOmit{}})
	var altLen int
	e.get(&altLen, `SELECT COALESCE(LENGTH(altbody), 0) FROM campaigns WHERE id=$1`, id)
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, sizeRefusedPrefix) || altLen != 0 || len(e.mediaOf(id)) != 5 {
		t.Fatalf("without media: HTTP %d %q, altbody %d, media %v", code, msg, altLen, e.mediaOf(id))
	}

	// The first file twice: stored once, five files, under the limit.
	if code, _, msg := e.saveSized(ua, id, map[string]any{"send_at": sendAt, "media": append(append([]int{}, media...), media[0])}); code != http.StatusOK {
		t.Fatalf("a file twice: HTTP %d %q", code, msg)
	}
	if got := e.mediaOf(id); len(got) != 5 {
		t.Fatalf("a file twice: stored %v", got)
	}

	// A sixth file and a deleted one (null): the six are stored, over the limit.
	var extra int
	e.get(&extra, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem','sixth.pdf','application/pdf','','{}') RETURNING id`)
	six := []any{}
	for _, m := range media {
		six = append(six, m)
	}
	six = append(six, extra, nil)
	code, _, msg = e.saveSized(ua, id, map[string]any{"send_at": sendAt, "media": six})
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, sizeRefusedPrefix) || len(e.mediaOf(id)) != 5 {
		t.Fatalf("six and null: HTTP %d %q, media %v", code, msg, e.mediaOf(id))
	}
}

// A save is checked with the tags it writes: a template may print more for a tag.
func TestMessageSizeSaveCountsTags(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id, sendAt := e.scheduledSized(ua, 5)
	body := `<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>{{ if gt (len .Campaign.Tags) 0 }}<p>` + strings.Repeat("x", 5_000_000) + `</p>{{ end }}`
	if code, _, msg := e.saveSized(ua, id, map[string]any{"send_at": sendAt, "body": body, "tags": []string{}}); code != http.StatusOK {
		t.Fatalf("no tag: HTTP %d %q", code, msg)
	}
	code, _, msg := e.saveSized(ua, id, map[string]any{"send_at": sendAt, "body": body, "tags": []string{"large"}})
	var tags string
	e.get(&tags, `SELECT COALESCE(array_to_string(tags, ','), '') FROM campaigns WHERE id=$1`, id)
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, sizeRefusedPrefix) || tags != "" {
		t.Fatalf("tag large: HTTP %d %q, tags %q", code, msg, tags)
	}
}

// A save with a recent rule of a campaign read as a draft that is scheduled before the save takes
// its lock keeps the schedule: it is checked, and refused over the limit.
func TestMessageSizeSaveRecentRuleScheduledMeanwhile(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(6)
	sendAt := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	e.db.MustExec(`UPDATE campaigns SET send_at=$2 WHERE id=$1`, id, sendAt)
	media := e.mediaOf(id)

	tx := e.db.MustBegin()
	defer tx.Rollback()
	tx.MustExec(`SELECT id FROM campaigns WHERE id=$1 FOR UPDATE`, id)
	var (
		wg   sync.WaitGroup
		code int
		msg  string
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		code, _, msg = e.saveSized(ua, id, map[string]any{"send_at": sendAt.Format(time.RFC3339), "media": media, "subject": "Edited",
			"recent_rule": models.RecentRule{Enabled: true, Days: models.RecentDays[0], Scope: models.RecentScopeAll}})
	}()
	waitFor(t, "the save waits for the lock", func() bool {
		var n int
		e.get(&n, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`)
		return n > 0
	})
	tx.MustExec(`UPDATE campaigns SET status='scheduled', updated_at=NOW() WHERE id=$1`, id)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	var subj string
	e.get(&subj, `SELECT subject FROM campaigns WHERE id=$1`, id)
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, sizeRefusedPrefix) || subj == "Edited" || e.status(id) != "scheduled" {
		t.Fatalf("HTTP %d %q, subject %q, status %s", code, msg, subj, e.status(id))
	}
}

// A file that cannot be read: the size is not known, and the start and the window refuse it (the
// sender could not send it either). Before, the window only warned and the start went through.
func TestMessageSizeUnreadableFileRefused(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(7)
	e.blobs.missing = map[string]bool{fmt.Sprintf("mem://c%d-file-6.pdf", id): true}

	pf := e.preflight(ua, id)
	if pf.level("size.failed") != "block" || pf.SizeError == "" {
		t.Fatalf("window: %+v", pf)
	}
	code, msg := e.statusAPI(ua, id, `{"status":"running"}`)
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, "메일 크기를 확인하지 못했습니다: ") || e.status(id) != "draft" {
		t.Fatalf("start: HTTP %d %q, status %s", code, msg, e.status(id))
	}
}

// The SES tenant header the sender adds is counted by the editor, the window and the start.
func TestMessageSizeCountsSESTenant(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(5)
	off := e.editorSize(ua, id, `{}`)
	// The limit is the size without the tenant: it passes.
	e.a.manager = e.newManager(off.EstimatedBytes)
	if v := e.editorSize(ua, id, `{}`); v.Exceeded {
		t.Fatalf("without the tenant: %+v", v)
	}
	cur, err := e.core.GetSESTenantSettings()
	if err != nil {
		t.Fatal(err)
	}
	name := "size-review-tenant"
	if _, err := e.core.UpdateSESTenantSettings(true, &name, cur.Revision); err != nil {
		t.Fatal(err)
	}
	on := e.editorSize(ua, id, `{}`)
	if !on.Exceeded || on.EstimatedBytes <= off.EstimatedBytes {
		t.Fatalf("with the tenant: %+v (without: %d)", on, off.EstimatedBytes)
	}
	if pf := e.preflight(ua, id); pf.level("size.exceeded") != "block" {
		t.Fatalf("window: %+v", pf)
	}
	if code, msg := e.statusAPI(ua, id, `{"status":"running"}`); code != http.StatusBadRequest || !strings.HasPrefix(msg, sizeRefusedPrefix) {
		t.Fatalf("start: HTTP %d %q", code, msg)
	}
}

// The answer of a save carries the last size block, as the GET does: the editor shows the answer.
func TestMessageSizeSaveAnswerKeepsLastBlock(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(6)
	camp, err := e.core.GetCampaign(id, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := e.newStore().BlockCampaignForSize(manager.MessageSizeBlock{CampaignID: id, UUID: camp.UUID, Name: camp.Name,
		Phase: manager.SizePhaseBeforeSend, BlockedAt: time.Now(), Estimated: 53_648_934, Limit: 38_000_000,
		Status: "draft", From: []string{"draft"}}); err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	code, data, msg := e.saveSized(ua, id, map[string]any{"subject": "Only the subject", "media": e.mediaOf(id)[:4]})
	if code != http.StatusOK {
		t.Fatalf("save: HTTP %d %q", code, msg)
	}
	var out struct {
		Subject       string         `json:"subject"`
		LastSizeBlock *sizeBlockView `json:"last_size_block"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Subject != "Only the subject" || out.LastSizeBlock == nil || out.LastSizeBlock.EstimatedBytes != 53_648_934 {
		t.Fatalf("answer: %+v", out)
	}
}

// A mail with no file is not refused for its size: there is nothing to take off, and it was sent
// before LST-126. The campaign start, the editor and a transactional mail let it go.
func TestMessageSizeNoFileNotRefused(t *testing.T) {
	const limit = 100_000
	e := newSizeEnvWith(t, false, 10, limit)
	ua := e.as(e.ua)
	id := e.sizeDraft(0)
	e.db.MustExec(`UPDATE campaigns SET body=$2 WHERE id=$1`, id, `<p>`+strings.Repeat("가", 42_000)+`<a href="{{ UnsubscribeURL }}">x</a></p>`)
	if v := e.editorSize(ua, id, `{}`); v.Exceeded || v.EstimatedBytes <= limit {
		t.Fatalf("editor: %+v", v)
	}
	if pf := e.preflight(ua, id); pf.level("size.exceeded") != "" {
		t.Fatalf("window: %+v", pf)
	}
	if code, msg := e.statusAPI(ua, id, `{"status":"running"}`); code != http.StatusOK {
		t.Fatalf("start: HTTP %d %q", code, msg)
	}

	// A transactional mail without a file, to three people, over the limit: all three go out.
	e.a.importer = subimporter.New(subimporter.Options{}, e.db.DB, &i18n.I18n{})
	e.a.cfg.FromEmail = "Team <team@crevasse.ai>"
	tpl := models.Template{Base: models.Base{ID: 778}, Type: models.TemplateTypeTx, Name: "tx", Subject: "big",
		Body: `<p>{{ .Tx.Data.text }}</p>`}
	if err := tpl.Compile(e.a.manager.GenericTemplateFuncs()); err != nil {
		t.Fatal(err)
	}
	e.a.manager.CacheTpl(tpl.ID, &tpl)
	emails := []string{"n1@example.com", "n2@example.com", "n3@example.com"}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	data, _ := json.Marshal(map[string]any{"subscriber_emails": emails, "subscriber_mode": "external", "template_id": tpl.ID,
		"data": map[string]any{"text": strings.Repeat("가", 42_000)}, "content_type": "html"})
	_ = w.WriteField("data", string(data))
	w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/tx", &buf)
	req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
	rec := httptest.NewRecorder()
	if err := e.a.SendTxMessage(echo.New().NewContext(req, rec)); err != nil {
		t.Fatalf("tx: %v", err)
	}
	waitFor(t, "three tx mails", func() bool {
		n := 0
		for _, a := range emails {
			n += e.mailsTo(a)
		}
		return n == 3
	})
}

// raceSaves holds campaign id's row, sends save a and then save b (each waits for the lock, in that
// order), lets them go and returns their HTTP codes.
func (e *sizeEnv) raceSaves(user auth.User, id int, a, b map[string]any) (int, int) {
	e.t.Helper()
	tx := e.db.MustBegin()
	defer tx.Rollback()
	tx.MustExec(`SELECT id FROM campaigns WHERE id=$1 FOR UPDATE`, id)
	waiting := func(n int) {
		waitFor(e.t, fmt.Sprintf("%d saves wait for the lock", n), func() bool {
			var c int
			e.get(&c, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`)
			return c >= n
		})
	}
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, more := range []map[string]any{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _, _ = e.saveSized(user, id, more)
		}()
		waiting(i + 1)
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
	wg.Wait()
	return codes[0], codes[1]
}

// Two saves of a scheduled campaign at once: one adds a file, the other leaves "media" out and makes
// the alt body long. Each is under the limit on its own; together they are over. What is stored
// while scheduled is never over the limit (the second is checked again with the file the first
// stored).
func TestMessageSizeConcurrentSaveKeptFiles(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id, sendAt := e.scheduledSized(ua, 4)
	var extra int
	e.get(&extra, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem','fifth.pdf','application/pdf','','{}') RETURNING id`)
	five := append(e.mediaOf(id), extra)
	ca, cb := e.raceSaves(ua, id,
		map[string]any{"send_at": sendAt, "media": five},
		map[string]any{"send_at": sendAt, "media": sizeOmit{}, "altbody": strings.Repeat("가", 510_000)})
	pf := e.preflight(ua, id)
	t.Logf("A %d, B %d, files %d, status %s, size %+v", ca, cb, len(e.mediaOf(id)), e.status(id), pf.CurrentSize)
	if e.status(id) == "scheduled" && pf.level("size.exceeded") == "block" {
		t.Fatalf("stored over the limit while scheduled: A %d, B %d, %+v", ca, cb, pf.CurrentSize)
	}
	if ca != http.StatusOK || cb != http.StatusBadRequest {
		t.Fatalf("A %d, B %d: want 200 and 400", ca, cb)
	}
}

// The same with the tags: one save adds a tag, the other leaves "tags" out and saves a body that
// prints much more for a tag.
func TestMessageSizeConcurrentSaveKeptTags(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id, sendAt := e.scheduledSized(ua, 5)
	body := `<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>{{ if gt (len .Campaign.Tags) 0 }}<p>` + strings.Repeat("가", 510_000) + `</p>{{ end }}`
	ca, cb := e.raceSaves(ua, id,
		map[string]any{"send_at": sendAt, "tags": []string{"large"}},
		map[string]any{"send_at": sendAt, "tags": sizeOmit{}, "body": body})
	pf := e.preflight(ua, id)
	t.Logf("A %d, B %d, status %s, size %+v", ca, cb, e.status(id), pf.CurrentSize)
	if e.status(id) == "scheduled" && pf.level("size.exceeded") == "block" {
		t.Fatalf("stored over the limit while scheduled: A %d, B %d, %+v", ca, cb, pf.CurrentSize)
	}
	if ca != http.StatusOK || cb != http.StatusBadRequest {
		t.Fatalf("A %d, B %d: want 200 and 400", ca, cb)
	}
}

// The last file taken off by one save while another keeps the files (no "media") and saves a body
// that prints much more when the campaign has no file: the sender reads no file as nil, and so
// does the check under the lock.
func TestMessageSizeConcurrentSaveLastFileRemoved(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id, sendAt := e.scheduledSized(ua, 1)
	var img strings.Builder
	for i := range 4 {
		var mid int
		name := fmt.Sprintf("c%d-inline-%d.png", id, i)
		e.get(&mid, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem',$1,'image/png','','{}') RETURNING id`, name)
		fmt.Fprintf(&img, `<img data-embed src="/uploads/%s">`, name)
	}
	body := `<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>` + img.String() +
		`{{ if eq .Campaign.MediaIDs nil }}<p>` + strings.Repeat("x", 12_000_000) + `</p>{{ end }}`
	ca, cb := e.raceSaves(ua, id,
		map[string]any{"send_at": sendAt, "media": []int{}},
		map[string]any{"send_at": sendAt, "media": sizeOmit{}, "body": body})
	pf := e.preflight(ua, id)
	t.Logf("A %d, B %d, files %d, status %s, size %+v", ca, cb, len(e.mediaOf(id)), e.status(id), pf.CurrentSize)
	if e.status(id) == "scheduled" && pf.level("size.exceeded") == "block" {
		t.Fatalf("stored over the limit while scheduled: A %d, B %d, %+v", ca, cb, pf.CurrentSize)
	}
	if ca != http.StatusOK || cb != http.StatusBadRequest {
		t.Fatalf("A %d, B %d: want 200 and 400", ca, cb)
	}
}

// The last tag taken off by one save while another keeps the tags (no "tags") and saves a body that
// prints much more when the campaign has no tag (nil, as the sender reads it).
func TestMessageSizeConcurrentSaveLastTagRemoved(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id, sendAt := e.scheduledSized(ua, 5)
	e.db.MustExec(`UPDATE campaigns SET tags='{large}' WHERE id=$1`, id)
	body := `<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>{{ if eq .Campaign.Tags nil }}<p>` + strings.Repeat("x", 5_000_000) + `</p>{{ end }}`
	ca, cb := e.raceSaves(ua, id,
		map[string]any{"send_at": sendAt, "tags": []string{}},
		map[string]any{"send_at": sendAt, "tags": sizeOmit{}, "body": body})
	pf := e.preflight(ua, id)
	t.Logf("A %d, B %d, status %s, size %+v", ca, cb, e.status(id), pf.CurrentSize)
	if e.status(id) == "scheduled" && pf.level("size.exceeded") == "block" {
		t.Fatalf("stored over the limit while scheduled: A %d, B %d, %+v", ca, cb, pf.CurrentSize)
	}
	if ca != http.StatusOK || cb != http.StatusBadRequest {
		t.Fatalf("A %d, B %d: want 200 and 400", ca, cb)
	}
}

// The editor counts the tags as a save writes them and the sender reads them (LST-126 review): the
// last tag taken off on the page is no tag (nil), not an empty list. A template that tells the two
// apart printed its no-tag text in the save, the schedule and the start, and the editor left it
// out (33.5MB "can be sent" against a 38.3MB refusal).
func TestMessageSizeEditorCountsTagsAsSaved(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id, sendAt := e.scheduledSized(ua, 5)
	body := `<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>{{ if eq .Campaign.Tags nil }}<p>` + strings.Repeat("x", 5_000_000) + `</p>{{ end }}`
	e.db.MustExec(`UPDATE campaigns SET tags='{large}', body=$2 WHERE id=$1`, id, body)

	// The tags as stored: the text is not printed, the mail is within the limit.
	if v := e.editorSize(ua, id, `{}`); v.Exceeded {
		t.Fatalf("stored tag: %+v", v)
	}
	// The last tag taken off on the page, and a tag of blanks only (a save drops it): over the limit.
	ed := e.editorSize(ua, id, `{"tags":[]}`)
	if !ed.Exceeded || !strings.HasPrefix(ed.Message, sizeRefusedPrefix) {
		t.Fatalf("editor, no tag: %+v", ed)
	}
	if v := e.editorSize(ua, id, `{"tags":["  "]}`); v != ed {
		t.Fatalf("editor, blank tag: %+v, want %+v", v, ed)
	}

	// The save of the same page is refused with the same words, and keeps the tag.
	code, _, msg := e.saveSized(ua, id, map[string]any{"send_at": sendAt, "tags": []string{}})
	var tags string
	e.get(&tags, `SELECT COALESCE(array_to_string(tags, ','), '') FROM campaigns WHERE id=$1`, id)
	if code != http.StatusBadRequest || msg != ed.Message || tags != "large" {
		t.Fatalf("save: HTTP %d %q, tags %q, want 400 %q", code, msg, tags, ed.Message)
	}

	// Stored as that save writes it (NULL): the editor without tags, the window, the schedule and the
	// start count the same mail.
	e.db.MustExec(`UPDATE campaigns SET tags=NULL, status='draft' WHERE id=$1`, id)
	if v := e.editorSize(ua, id, `{}`); v != ed {
		t.Fatalf("editor, stored no tag: %+v, want %+v", v, ed)
	}
	if pf := e.preflight(ua, id); pf.CurrentSize == nil || *pf.CurrentSize != ed {
		t.Fatalf("preflight: %+v, want %+v", pf.CurrentSize, ed)
	}
	for _, st := range []string{"scheduled", "running"} {
		if code, msg := e.statusAPI(ua, id, `{"status":"`+st+`"}`); code != http.StatusBadRequest || msg != ed.Message {
			t.Fatalf("%s: HTTP %d %q, want 400 %q", st, code, msg, ed.Message)
		}
	}

	// An empty list stored (not NULL, as older rows may have) is read as one by the sender: the page,
	// which leaves unchanged tags out, counts the stored value too.
	e.db.MustExec(`UPDATE campaigns SET tags='{}' WHERE id=$1`, id)
	v := e.editorSize(ua, id, `{}`)
	if pf := e.preflight(ua, id); v.Exceeded || pf.CurrentSize == nil || *pf.CurrentSize != v {
		t.Fatalf("stored empty list: editor %+v, preflight %+v", v, pf.CurrentSize)
	}
	if len(e.fake.Mails()) != 0 {
		t.Fatalf("%d mails", len(e.fake.Mails()))
	}
}

// LST-126 (2026-12-17 decision): the verdict is made on the campaign as the change leaves it, under
// its lock, never on what a request said or on what was read before the lock. A start that waits
// for a save which takes the last tag off is judged with no tag: the body the template prints then
// takes the mail over the limit, and the start is refused with the size, not let through or
// refused as "changed".
func TestMessageSizeStartJudgedAfterConcurrentSave(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(5)
	body := `<p>Hi <a href="{{ UnsubscribeURL }}">x</a></p>{{ if eq .Campaign.Tags nil }}<p>` + strings.Repeat("x", 5_000_000) + `</p>{{ end }}`
	e.db.MustExec(`UPDATE campaigns SET tags='{large}', body=$2 WHERE id=$1`, id, body)

	tx := e.db.MustBegin()
	defer tx.Rollback()
	tx.MustExec(`SELECT id FROM campaigns WHERE id=$1 FOR UPDATE`, id)
	waiting := func(n int) {
		waitFor(t, fmt.Sprintf("%d changes wait for the lock", n), func() bool {
			var c int
			e.get(&c, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`)
			return c >= n
		})
	}
	var (
		wg        sync.WaitGroup
		saveCode  int
		startCode int
		startMsg  string
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		saveCode, _, _ = e.saveSized(ua, id, map[string]any{"tags": []string{}})
	}()
	waiting(1)
	go func() {
		defer wg.Done()
		startCode, startMsg = e.statusAPI(ua, id, `{"status":"running"}`)
	}()
	waiting(2)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	ed := e.editorSize(ua, id, `{}`)
	t.Logf("save %d, start %d %q, editor %+v", saveCode, startCode, startMsg, ed)
	if saveCode != http.StatusOK || startCode != http.StatusBadRequest || !ed.Exceeded || startMsg != ed.Message {
		t.Fatalf("save %d, start %d %q: want 200, and 400 %q", saveCode, startCode, startMsg, ed.Message)
	}
	if st := e.status(id); st != "draft" {
		t.Fatalf("status %s", st)
	}
	if len(e.fake.Mails()) != 0 {
		t.Fatalf("%d mails", len(e.fake.Mails()))
	}
}

// The sender and a change judge by one calculation: the size the sender stopped a campaign for at
// its send time is the size a schedule of the same campaign is refused with.
func TestMessageSizeSenderAndChangeJudgeAlike(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	id := e.sizeDraft(5)
	e.db.MustExec(`UPDATE campaigns SET send_at=NOW()+INTERVAL '1 hour' WHERE id=$1`, id)
	if code, msg := e.statusAPI(ua, id, `{"status":"scheduled"}`); code != http.StatusOK {
		t.Fatalf("schedule: HTTP %d %s", code, msg)
	}
	// A sixth file written past the API (as a template or a file could change), and it is due.
	var mid int
	e.get(&mid, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem','late.pdf','application/pdf','','{}') RETURNING id`)
	e.db.MustExec(`INSERT INTO campaign_media(campaign_id,media_id,filename) VALUES($1,$2,'late.pdf')`, id, mid)
	e.db.MustExec(`UPDATE campaigns SET send_at=NOW()-INTERVAL '1 second' WHERE id=$1`, id)

	e.scan = true
	e.a.manager = e.newManager(0)
	waitFor(t, "the sender's block", func() bool { return e.status(id) == "draft" })
	e.scan = false
	e.a.manager = e.newManager(0)
	b, code := e.lastBlock(ua, id)
	if code != http.StatusOK || b == nil {
		t.Fatalf("last_size_block %+v (HTTP %d)", b, code)
	}

	e.db.MustExec(`UPDATE campaigns SET send_at=NOW()+INTERVAL '1 hour' WHERE id=$1`, id)
	code, msg := e.statusAPI(ua, id, `{"status":"scheduled"}`)
	if want := e.a.sizeText(b.EstimatedBytes, b.LimitBytes); code != http.StatusBadRequest || msg != want {
		t.Fatalf("schedule: HTTP %d %q, want 400 %q (the sender's %d bytes)", code, msg, want, b.EstimatedBytes)
	}
	if len(e.fake.Mails()) != 0 {
		t.Fatalf("%d mails", len(e.fake.Mails()))
	}
}

// LST-126 review (round 6): a save of a scheduled campaign that clears its template (template_id
// null) is sent with the default template, and it is judged so. The default template here holds an
// inline image that takes the mail over the limit; the campaign's own template does not. The save
// is refused, and the campaign keeps its template and its schedule.
func TestMessageSizeSaveClearedTemplateUsesDefault(t *testing.T) {
	e := newSizeEnv(t, false)
	ua := e.as(e.ua)
	var plain, prevDefault, withImage int
	e.get(&plain, `INSERT INTO templates(name,type,subject,body) VALUES('plain','campaign','','<div>{{ template "content" . }}</div>') RETURNING id`)
	e.get(&prevDefault, `SELECT COALESCE((SELECT id FROM templates WHERE is_default), 0)`)
	img := fmt.Sprintf("tpl-inline-%d.png", plain)
	var mid int
	e.get(&mid, `INSERT INTO media(uuid,provider,filename,content_type,thumb,meta) VALUES(gen_random_uuid(),'filesystem',$1,'image/png','','{}') RETURNING id`, img)
	e.get(&withImage, `INSERT INTO templates(name,type,subject,body) VALUES('image','campaign','',$1) RETURNING id`,
		`<div><img data-embed src="/uploads/`+img+`">{{ template "content" . }}</div>`)
	e.db.MustExec(`UPDATE templates SET is_default=(id=$1)`, withImage)
	t.Cleanup(func() { e.db.MustExec(`UPDATE templates SET is_default=(id=$1)`, prevDefault) })

	id := e.sizeDraft(5)
	sendAt := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	e.db.MustExec(`UPDATE campaigns SET send_at=$2, template_id=$3 WHERE id=$1`, id, sendAt, plain)
	if code, msg := e.statusAPI(ua, id, `{"status":"scheduled"}`); code != http.StatusOK {
		t.Fatalf("schedule with the plain template: HTTP %d %s", code, msg)
	}

	// The default template named: refused.
	code, _, msg := e.saveSized(ua, id, map[string]any{"send_at": sendAt.Format(time.RFC3339), "template_id": withImage})
	if code != http.StatusBadRequest || !strings.HasPrefix(msg, sizeRefusedPrefix) {
		t.Fatalf("default template named: HTTP %d %q", code, msg)
	}
	// The template cleared (null): sent with the default one, refused with the same size.
	code2, _, msg2 := e.saveSized(ua, id, map[string]any{"send_at": sendAt.Format(time.RFC3339), "template_id": nil})
	var tpl *int
	e.get(&tpl, `SELECT template_id FROM campaigns WHERE id=$1`, id)
	if code2 != http.StatusBadRequest || msg2 != msg || tpl == nil || *tpl != plain || e.status(id) != "scheduled" {
		t.Fatalf("template cleared: HTTP %d %q (want 400 %q), template %v, status %s", code2, msg2, msg, tpl, e.status(id))
	}
	if pf := e.preflight(ua, id); pf.level("size.exceeded") != "" {
		t.Fatalf("stored over the limit: %+v", pf.CurrentSize)
	}
}
