package email

// AXM (LST-126): MessageSize must be the size of the mail the SMTP server receives. Each case is
// measured, then sent to a local SMTP server, and the two sizes must be equal.

import (
	"fmt"
	"mime"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/testutil/fakesmtp"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
)

func TestEncodedSize(t *testing.T) {
	for _, c := range []struct{ n, want int64 }{
		{-1, 0}, {0, 0}, {1, 6}, {2, 6}, {3, 6}, {4, 10}, {56, 78}, {57, 78}, {58, 84}, {114, 156}, {115, 162},
		{4_900_000, 6_705_266},
	} {
		if got := EncodedSize(c.n); got != c.want {
			t.Errorf("EncodedSize(%d) = %d, want %d", c.n, got, c.want)
		}
	}
	// Against the pool's own writer: an attachment adds exactly its encoded size.
	for _, n := range []int{1, 2, 3, 56, 57, 58, 1000} {
		base := smtppool.Email{From: "a@example.com", To: []string{"b@example.com"}, Subject: "s", Text: []byte("x"),
			// A Message-Id of its own: the one the pool makes up varies in length (Push sets one).
			Headers: textproto.MIMEHeader{"Message-Id": {"<fixed@example.com>"}},
			Attachments: []smtppool.Attachment{{Filename: "f", Header: attHeader("f.bin", "application/octet-stream", false, "")}}}
		empty, err := base.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		base.Attachments[0].Content = []byte(strings.Repeat("z", n))
		full, err := base.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		// The two mails have different random boundaries of the same length.
		if got := int64(len(full) - len(empty)); got != EncodedSize(int64(n)) {
			t.Errorf("%d bytes: the pool wrote %d, EncodedSize %d", n, got, EncodedSize(int64(n)))
		}
	}
}

// attHeader is an attachment header as the manager makes it (LST-124 quoting).
func attHeader(name, typ string, inline bool, cid string) textproto.MIMEHeader {
	disp := "attachment"
	if inline {
		disp = "inline"
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": name}))
	h.Set("Content-Type", mime.FormatMediaType(typ, map[string]string{"name": name}))
	h.Set("Content-Transfer-Encoding", "base64")
	if cid != "" {
		h.Set("Content-ID", "<"+cid+">")
	}
	return h
}

func file(name string, n int, inline bool) models.Attachment {
	cid := ""
	if inline {
		cid = fmt.Sprintf("%x@email", len(name)+n)
	}
	return models.Attachment{Name: name, Content: []byte(strings.Repeat("\x07", n)), IsInline: inline,
		Header: attHeader(name, "application/pdf", inline, cid)}
}

func TestMessageSizeMatchesSMTP(t *testing.T) {
	srv := fakesmtp.New(t)
	e, err := New("email", Server{
		Name: "a", TLSType: "none", AuthProtocol: "none",
		EmailHeaders: map[string]string{"X-Server": "서버 머리말"},
		Opt:          smtppool.Opt{Host: srv.Host, Port: srv.Port, MaxConns: 1, IdleTimeout: time.Second, PoolWaitTimeout: 5 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	long := strings.Repeat("한글 본문입니다. ", 4000)
	hdr := func(kv ...string) textproto.MIMEHeader {
		h := textproto.MIMEHeader{}
		for i := 0; i+1 < len(kv); i += 2 {
			h.Set(kv[i], kv[i+1])
		}
		return h
	}
	base := models.Message{From: "Sender <s@example.com>", To: []string{"r@example.com"}, Subject: "제목",
		ContentType: "html", Body: []byte("<p>hi</p>")}
	with := func(f func(m *models.Message)) models.Message {
		m := base
		f(&m)
		return m
	}
	cases := map[string]models.Message{
		"no attachment":  base,
		"plain":          with(func(m *models.Message) { m.ContentType = "plain"; m.Body = []byte("plain body") }),
		"plain no crlf":  with(func(m *models.Message) { m.ContentType = "plain"; m.Body = []byte("x") }),
		"altbody":        with(func(m *models.Message) { m.AltBody = []byte("alt") }),
		"long korean":    with(func(m *models.Message) { m.Body = []byte(long); m.AltBody = []byte(long); m.Subject = strings.Repeat("긴 제목 ", 60) }),
		"korean headers": with(func(m *models.Message) { m.Headers = hdr("X-Note", strings.Repeat("머리말 값 ", 50), "Reply-To", "회신 <r@example.com>") }),
		"bcc cc":         with(func(m *models.Message) { m.Headers = hdr("Bcc", "x@example.com, y@example.com", "Cc", "z@example.com") }),
		"tenant":         with(func(m *models.Message) { m.AxmSESTenant = "team-tenant_01" }),
	}
	for _, n := range []int{0, 1, 2, 3, 56, 57, 58} {
		n := n
		cases[fmt.Sprintf("file %d bytes", n)] = with(func(m *models.Message) { m.Attachments = []models.Attachment{file("f.pdf", n, false)} })
	}
	cases["several files"] = with(func(m *models.Message) {
		m.Attachments = []models.Attachment{file("a.pdf", 1000, false), file("b.pdf", 57*3+1, false), file("c.pdf", 5, false)}
	})
	cases["korean and special names"] = with(func(m *models.Message) {
		m.Attachments = []models.Attachment{file("한글 선물.pdf", 300, false), file("[Both-Gift-Sets]-a b.pdf", 300, false),
			file(strings.Repeat("가", 110)+".pdf", 300, false)}
	})
	cases["cid only"] = with(func(m *models.Message) { m.Attachments = []models.Attachment{file("i.png", 700, true)} })
	cases["cid and files"] = with(func(m *models.Message) {
		m.AltBody = []byte("alt")
		m.Attachments = []models.Attachment{file("i.png", 700, true), file("a.pdf", 900, false)}
	})
	cases["cid files plain"] = with(func(m *models.Message) {
		m.ContentType = "plain"
		m.Attachments = []models.Attachment{file("a.pdf", 900, false)}
	})

	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			srv.Reset()
			est, err := e.MessageSize(m)
			if err != nil {
				t.Fatal(err)
			}
			if bound := e.MessageSizeAtMost(m); bound < est {
				t.Errorf("bound %d is below the size %d", bound, est)
			}
			// The size without the content: the same, from Size.
			noContent := m
			noContent.Attachments = nil
			for _, a := range m.Attachments {
				a.Size, a.Content = int64(len(a.Content)), nil
				noContent.Attachments = append(noContent.Attachments, a)
			}
			if got, err := e.MessageSize(noContent); err != nil || got != est {
				t.Errorf("without the content: %d (%v), want %d", got, err, est)
			}
			if err := e.Push(m); err != nil {
				t.Fatal(err)
			}
			mails := srv.Mails()
			if len(mails) != 1 {
				t.Fatalf("%d mails received", len(mails))
			}
			if got := int64(len(mails[0])); got != est {
				t.Errorf("received %d bytes, MessageSize %d", got, est)
			}
		})
	}
}

// Of several servers that may send a mail, the largest size counts.
func TestMessageSizeLargestServer(t *testing.T) {
	srv := fakesmtp.New(t)
	opt := smtppool.Opt{Host: srv.Host, Port: srv.Port, MaxConns: 1, IdleTimeout: time.Second, PoolWaitTimeout: 5 * time.Second}
	e, err := New("email",
		Server{Name: "a", TLSType: "none", AuthProtocol: "none", Opt: opt},
		Server{Name: "b", TLSType: "none", AuthProtocol: "none", Opt: opt, EmailHeaders: map[string]string{"X-Long": strings.Repeat("x", 500)}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	m := models.Message{From: "s@example.com", To: []string{"r@example.com"}, Subject: "s", ContentType: "html", Body: []byte("b")}
	est, err := e.MessageSize(m)
	if err != nil {
		t.Fatal(err)
	}
	most := int64(0)
	for range 20 {
		srv.Reset()
		if err := e.Push(m); err != nil {
			t.Fatal(err)
		}
		most = max(most, int64(len(srv.Mails()[0])))
	}
	if most != est {
		t.Errorf("largest received %d, MessageSize %d", most, est)
	}
}
