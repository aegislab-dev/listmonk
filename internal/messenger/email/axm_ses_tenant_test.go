package email

import (
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/knadh/listmonk/internal/testutil/fakesmtp"
	"github.com/knadh/listmonk/models"
	"github.com/knadh/smtppool/v2"
)

// newFakeEmailer is an Emailer that sends to a fake SMTP server with the given server headers.
func newFakeEmailer(t *testing.T, headers map[string]string) (*Emailer, *fakesmtp.Server) {
	t.Helper()
	f := fakesmtp.New(t)
	e, err := New("email", Server{
		Name: "fake", TLSType: "none", AuthProtocol: "none", EmailHeaders: headers,
		Opt: smtppool.Opt{Host: f.Host, Port: f.Port, MaxConns: 1, IdleTimeout: time.Second, PoolWaitTimeout: 5 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	return e, f
}

// got waits for n mails and returns them.
func got(t *testing.T, f *fakesmtp.Server, n int) []string {
	t.Helper()
	for i := 0; i < 100; i++ {
		if m := f.Mails(); len(m) >= n {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected %d mails, got %d", n, len(f.Mails()))
	return nil
}

// tenantLines counts the lines of a raw mail that start the header X-SES-TENANT, in any letter case.
func tenantLines(raw string) []string {
	var out []string
	for _, l := range strings.Split(raw, "\n") {
		if strings.HasPrefix(strings.ToLower(l), "x-ses-tenant:") {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

func send(t *testing.T, e *Emailer, f *fakesmtp.Server, m models.Message) string {
	t.Helper()
	f.Reset()
	m.From, m.To, m.Subject, m.ContentType, m.Body = "a@x.test", []string{"b@y.test"}, "s", "plain", []byte("hi")
	if err := e.Push(m); err != nil {
		t.Fatal(err)
	}
	return got(t, f, 1)[0]
}

func hdr(h map[string]string) map[string][]string {
	out := map[string][]string{}
	for k, v := range h {
		out[k] = []string{v}
	}
	return out
}

// E1: whatever a campaign sets, the mail has one X-SES-TENANT line, the team's, and the server's
// configuration set.
func TestCampaignMailTenantCannotBeOverridden(t *testing.T) {
	e, f := newFakeEmailer(t, map[string]string{"X-SES-CONFIGURATION-SET": "newsletter", "X-SES-TENANT": "server-x"})
	for name, h := range map[string]map[string]string{
		"upper":      {"X-SES-TENANT": "tenant-b"},
		"lower":      {"x-ses-tenant": "tenant-b"},
		"config set": {"X-SES-CONFIGURATION-SET": "evil", "x-ses-configuration-set": "evil"},
		"name crlf":  {"X-A: 1\r\nX-SES-TENANT": "tenant-b"},
		"name space": {"X-SES-TENANT ": "tenant-b"},
		"name tab":   {"X-SES-TENANT\t": "tenant-b"},
		"value crlf": {"X-Other": "x\r\nX-SES-TENANT: evil"},
		"ctype crlf": {"Content-Type": "text/plain\r\nX-SES-TENANT: evil"},
	} {
		raw := send(t, e, f, models.Message{Campaign: &models.Campaign{}, Headers: hdr(h), AxmSESTenant: "tenant-a"})
		if l := tenantLines(raw); len(l) != 1 || l[0] != "X-Ses-Tenant: tenant-a" && l[0] != "X-SES-TENANT: tenant-a" {
			t.Errorf("%s: tenant lines %q\n%s", name, l, raw)
		}
		msg, err := mail.ReadMessage(strings.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if v := msg.Header.Get("X-SES-TENANT"); v != "tenant-a" {
			t.Errorf("%s: tenant %q", name, v)
		}
		if v := msg.Header["X-Ses-Configuration-Set"]; len(v) != 1 || v[0] != "newsletter" {
			t.Errorf("%s: configuration set %q", name, v)
		}
	}
}

// E2: no tenant on the message means none in the mail, even when the server sets one.
func TestCampaignMailWithoutTenantHasNone(t *testing.T) {
	e, f := newFakeEmailer(t, map[string]string{"X-SES-TENANT": "server-x"})
	raw := send(t, e, f, models.Message{Campaign: &models.Campaign{}, Headers: hdr(map[string]string{"X-SES-TENANT": "tenant-b"})})
	if l := tenantLines(raw); len(l) != 0 {
		t.Fatalf("tenant lines %q", l)
	}
}

// A tenant name that is not a valid SES tenant name is not attached.
func TestInvalidTenantNotAttached(t *testing.T) {
	e, f := newFakeEmailer(t, nil)
	for _, bad := range []string{"a b", "a\r\nX-Evil: 1", "a.b", "가나", strings.Repeat("a", 65)} {
		raw := send(t, e, f, models.Message{Campaign: &models.Campaign{}, AxmSESTenant: bad})
		if l := tenantLines(raw); len(l) != 0 {
			t.Errorf("%q: tenant lines %q", bad, l)
		}
	}
}

// E5: a transactional message (no campaign) keeps its own SES headers, which replace the server's;
// a header that cannot be one is still dropped.
func TestTransactionalMailKeepsItsHeaders(t *testing.T) {
	e, f := newFakeEmailer(t, map[string]string{"X-SES-CONFIGURATION-SET": "newsletter"})
	raw := send(t, e, f, models.Message{Headers: hdr(map[string]string{
		"X-SES-CONFIGURATION-SET": "tx-set", "X-SES-TENANT": "tx-tenant",
		"X-Bad Name": "1", "X-Crlf": "a\r\nX-Injected: 1",
	})})
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if v := msg.Header.Get("X-Ses-Configuration-Set"); v != "tx-set" {
		t.Errorf("configuration set %q", v)
	}
	if v := msg.Header.Get("X-Ses-Tenant"); v != "tx-tenant" {
		t.Errorf("tenant %q", v)
	}
	if msg.Header.Get("X-Injected") != "" || strings.Contains(raw, "X-Bad Name") || strings.Contains(raw, "X-Crlf") {
		t.Errorf("a bad header went out:\n%s", raw)
	}
}

// The server's X-SES-TENANT never goes out on a transactional mail either.
func TestServerTenantHeaderDropped(t *testing.T) {
	e, f := newFakeEmailer(t, map[string]string{"X-SES-TENANT": "server-x"})
	raw := send(t, e, f, models.Message{})
	if l := tenantLines(raw); len(l) != 0 {
		t.Fatalf("tenant lines %q", l)
	}
}
