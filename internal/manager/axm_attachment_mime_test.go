package manager

// AXM (LST-124): attachment file names must reach the receiver unchanged. Campaign #134/#136
// (2026-12-16) failed for every recipient because SES refused the bare
// "filename=[Both-Gift-Sets]-..." parameter. These tests read the attachment headers back with
// the standard parser (mime.ParseMediaType), first as built and then from a real SMTP DATA.

import (
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/messenger/email"
	"github.com/knadh/listmonk/internal/testutil/fakesmtp"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
)

// axmMimeNames are the file names the attachment headers must carry unchanged.
var axmMimeNames = []struct {
	name, file string
	// raw is a piece both raw headers must contain (quoting or RFC 2231 encoding), "" = no check.
	raw string
}{
	{"incident", "[Both-Gift-Sets]-BRMUD-Christmas-at-the-Commissary.pdf", `="[Both-Gift-Sets]-BRMUD-Christmas-at-the-Commissary.pdf"`},
	{"space", "gift set.pdf", `="gift set.pdf"`},
	{"korean", "한글 선물.pdf", "*=utf-8''"},
	{"double quote", `a"b.pdf`, `="a\"b.pdf"`},
	{"backslash", `a\b.pdf`, `="a\\b.pdf"`},
	{"tspecials", `x()<>@,;:/?=[]y.pdf`, `="x()<>@,;:/?=[]y.pdf"`},
	{"percent", "100%.pdf", ""},
	{"plain", "plain.pdf", ""},
	// Long names (review of LST-124): one parameter line would pass the 998 octet limit of an
	// SMTP line, so the name goes out in RFC 2231 continuations. 110 x "가" is the reviewer's case.
	{"long korean", strings.Repeat("가", 110) + ".pdf", "*0*=utf-8''"},
	{"long ascii", "[" + strings.Repeat(`a"b\c d;`, 150) + "].pdf", `*0="[a\"b\\c d;`},
	// Just under the limit: one parameter, on its own folded line.
	{"korean 100", strings.Repeat("가", 100) + ".pdf", "*=utf-8''"},
}

// axmCheckAttachmentHeader parses both headers of an attachment part and checks the names.
// sent is false for a header read back from a received mail: the reader has unfolded it, so its
// line lengths are checked on the raw DATA instead.
func axmCheckAttachmentHeader(t *testing.T, h textproto.MIMEHeader, wantDisp, wantType, file, raw string, sent bool) {
	t.Helper()
	ct, cd := h.Get("Content-Type"), h.Get("Content-Disposition")

	typ, p, err := mime.ParseMediaType(ct)
	if err != nil {
		t.Errorf("Content-Type %q: %v", ct, err)
	} else {
		if typ != wantType {
			t.Errorf("Content-Type %q: type %q, want %q", ct, typ, wantType)
		}
		if p["name"] != file {
			t.Errorf("Content-Type %q: name %q, want %q", ct, p["name"], file)
		}
	}

	disp, p, err := mime.ParseMediaType(cd)
	if err != nil {
		t.Errorf("Content-Disposition %q: %v", cd, err)
	} else {
		if disp != wantDisp {
			t.Errorf("Content-Disposition %q: %q, want %q", cd, disp, wantDisp)
		}
		if p["filename"] != file {
			t.Errorf("Content-Disposition %q: filename %q, want %q", cd, p["filename"], file)
		}
	}

	if raw != "" {
		if !strings.Contains(ct, "name"+raw) {
			t.Errorf("Content-Type %q: want name%s", ct, raw)
		}
		if !strings.Contains(cd, "filename"+raw) {
			t.Errorf("Content-Disposition %q: want filename%s", cd, raw)
		}
	}
	if sent {
		axmCheckHeaderLines(t, "Content-Type", ct)
		axmCheckHeaderLines(t, "Content-Disposition", cd)
	}
}

// axmSMTPLineMax is the longest line SMTP takes, without CRLF (RFC 5321 4.5.3.1.6, RFC 5322 2.1.1).
const axmSMTPLineMax = 998

// axmCheckHeaderLines checks that a header value only breaks as a fold (CRLF then a space) and
// that every line of "Key: value" stays within the SMTP line limit.
func axmCheckHeaderLines(t *testing.T, key, value string) {
	t.Helper()
	for i, l := range strings.Split(key+": "+value, "\r\n") {
		if strings.ContainsAny(l, "\r\n") {
			t.Errorf("%s: bare CR or LF in line %d: %q", key, i, l)
		}
		if i > 0 && !strings.HasPrefix(l, " ") {
			t.Errorf("%s: line %d is not a folded line: %q", key, i, l)
		}
		if len(l) > axmSMTPLineMax {
			t.Errorf("%s: line %d is %d octets, limit %d", key, i, len(l), axmSMTPLineMax)
		}
	}
}

func TestAxmAttachmentHeaderFileNames(t *testing.T) {
	for _, c := range axmMimeNames {
		t.Run(c.name, func(t *testing.T) {
			h := MakeAttachmentHeader(c.file, "", "")
			if cd := h.Get("Content-Disposition"); strings.Contains(cd, "\r\n") {
				t.Logf("folded:\nContent-Disposition: %s", cd)
			}
			axmCheckAttachmentHeader(t, h, "attachment", "application/octet-stream", c.file, c.raw, true)
			if got := h.Get("Content-Transfer-Encoding"); got != "base64" {
				t.Errorf("Content-Transfer-Encoding %q, want base64", got)
			}
			if got := h.Get("Content-ID"); got != "" {
				t.Errorf("attachment has Content-ID %q", got)
			}

			h = MakeInlineAttachmentHeader(c.file, "", "image/png", "cid-1@listmonk")
			axmCheckAttachmentHeader(t, h, "inline", "image/png", c.file, c.raw, true)
			if got := h.Get("Content-ID"); got != "<cid-1@listmonk>" {
				t.Errorf("Content-ID %q", got)
			}
			if got := h.Get("Content-Transfer-Encoding"); got != "base64" {
				t.Errorf("Content-Transfer-Encoding %q, want base64", got)
			}
		})
	}
}

// The given content type keeps its own parameters; only name is set (once) from the file name.
func TestAxmAttachmentHeaderContentType(t *testing.T) {
	file := "[a b].txt"
	for _, c := range []struct {
		in, typ string
		params  map[string]string
	}{
		{"text/plain; charset=utf-8", "text/plain", map[string]string{"charset": "utf-8", "name": file}},
		{"text/plain; charset=utf-8; name=old.txt", "text/plain", map[string]string{"charset": "utf-8", "name": file}},
		{"Application/PDF", "application/pdf", map[string]string{"name": file}},
		{"application/pdf; broken=[x", "application/pdf", map[string]string{"name": file}},
		{"not a type", "application/octet-stream", map[string]string{"name": file}},
		{"", "application/octet-stream", map[string]string{"name": file}},
	} {
		h := MakeAttachmentHeader(file, "quoted-printable", c.in)
		ct := h.Get("Content-Type")
		if n := strings.Count(strings.ToLower(ct), "name"); n != 1 {
			t.Errorf("%q -> %q: name appears %d times", c.in, ct, n)
		}
		typ, p, err := mime.ParseMediaType(ct)
		if err != nil {
			t.Errorf("%q -> %q: %v", c.in, ct, err)
			continue
		}
		if typ != c.typ || len(p) != len(c.params) {
			t.Errorf("%q -> %q: got %q %v, want %q %v", c.in, ct, typ, p, c.typ, c.params)
			continue
		}
		for k, v := range c.params {
			if p[k] != v {
				t.Errorf("%q -> %q: %s=%q, want %q", c.in, ct, k, p[k], v)
			}
		}
		if got := h.Get("Content-Transfer-Encoding"); got != "quoted-printable" {
			t.Errorf("Content-Transfer-Encoding %q", got)
		}
	}
}

// axmMailPart is a leaf part of a received mail.
type axmMailPart struct {
	header textproto.MIMEHeader
	body   []byte
}

// axmLeafParts walks a multipart body and returns its leaf parts.
func axmLeafParts(t *testing.T, ct string, body io.Reader) []axmMailPart {
	t.Helper()
	typ, p, err := mime.ParseMediaType(ct)
	if err != nil {
		t.Fatalf("Content-Type %q: %v", ct, err)
	}
	if !strings.HasPrefix(typ, "multipart/") {
		t.Fatalf("not multipart: %q", ct)
	}
	var out []axmMailPart
	r := multipart.NewReader(body, p["boundary"])
	for {
		part, err := r.NextRawPart()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(strings.ToLower(part.Header.Get("Content-Type")), "multipart/") {
			out = append(out, axmLeafParts(t, part.Header.Get("Content-Type"), part)...)
			continue
		}
		b, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, axmMailPart{header: part.Header, body: b})
	}
}

// The real path: Emailer.Push (smtppool) sends the attachments to a loopback SMTP server and the
// attachment parts of the received DATA carry the names unchanged. No SES, no real recipient.
func TestAxmAttachmentFileNamesOverSMTP(t *testing.T) {
	f := fakesmtp.New(t)
	e, err := email.New("email", email.Server{
		Name: "fake", TLSType: "none", AuthProtocol: "none",
		Opt: smtppool.Opt{Host: f.Host, Port: f.Port, MaxConns: 1, IdleTimeout: time.Second, PoolWaitTimeout: 5 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })

	for _, inline := range []bool{false, true} {
		f.Reset()
		m := models.Message{From: "a@x.test", To: []string{"b@y.test"}, Subject: "s", ContentType: "html", Body: []byte("<p>hi</p>")}
		want := map[string][]byte{}
		for _, c := range axmMimeNames {
			content := []byte("fake content " + c.name)
			want[c.file] = content
			a := models.Attachment{Name: c.file, Content: content}
			if inline {
				a.Header, a.IsInline = MakeInlineAttachmentHeader(c.file, "", "image/png", MakeContentID(c.file)), true
			} else {
				a.Header = MakeAttachmentHeader(c.file, "base64", "application/pdf")
			}
			m.Attachments = append(m.Attachments, a)
		}
		if err := e.Push(m); err != nil {
			t.Fatal(err)
		}
		var raw string
		for i := 0; i < 250 && raw == ""; i++ {
			if ms := f.Mails(); len(ms) > 0 {
				raw = ms[0]
			} else {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if raw == "" {
			t.Fatal("no mail received")
		}

		// Every line that went over SMTP stays within the line limit.
		longest := 0
		for i, l := range strings.Split(raw, "\r\n") {
			longest = max(longest, len(l))
			if len(l) > axmSMTPLineMax {
				t.Errorf("inline=%v: DATA line %d is %d octets: %.80q...", inline, i, len(l), l)
			}
		}
		t.Logf("inline=%v: longest DATA line %d octets", inline, longest)

		msg, err := mail.ReadMessage(strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		disp, typ := "attachment", "application/pdf"
		if inline {
			disp, typ = "inline", "image/png"
		}
		seen := 0
		for _, p := range axmLeafParts(t, msg.Header.Get("Content-Type"), msg.Body) {
			cd := p.header.Get("Content-Disposition")
			if cd == "" {
				continue
			}
			seen++
			_, params, _ := mime.ParseMediaType(cd)
			file := params["filename"]
			c := struct{ name, file, raw string }{}
			for _, n := range axmMimeNames {
				if n.file == file {
					c = n
				}
			}
			if c.file == "" {
				t.Errorf("inline=%v: unknown attachment part: Content-Disposition %q, Content-Type %q", inline, cd, p.header.Get("Content-Type"))
				continue
			}
			t.Run(disp+"/"+c.name, func(t *testing.T) {
				t.Logf("Content-Type: %s\nContent-Disposition: %s", p.header.Get("Content-Type"), cd)
				axmCheckAttachmentHeader(t, p.header, disp, typ, c.file, c.raw, false)
				b, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\r", "", "\n", "").Replace(string(p.body)))
				if err != nil || string(b) != string(want[c.file]) {
					t.Errorf("content %q (%v), want %q", b, err, want[c.file])
				}
			})
		}
		if seen != len(axmMimeNames) {
			t.Errorf("inline=%v: %d attachment parts, want %d", inline, seen, len(axmMimeNames))
		}
	}
}
