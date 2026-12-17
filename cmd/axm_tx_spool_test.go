package main

import (
	"net/textproto"
	"os"
	"testing"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-126): the spool of a transactional request gives back its messages in order, with the
// attachments, and leaves no file.
func TestTxSpool(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, err := newTxSpool()
	if err != nil {
		t.Fatal(err)
	}
	name := s.f.Name()
	if fi, err := os.Stat(name); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("spool file mode %v %v", fi.Mode(), err)
	}
	atts := []models.Attachment{{Name: "a.pdf", Content: []byte("pdf")}}
	for _, to := range []string{"1@example.com", "2@example.com", "3@example.com"} {
		if err := s.add(models.Message{To: []string{to}, Subject: "제목 " + to, Body: []byte("본문 " + to), AltBody: []byte("alt"),
			Headers: textproto.MIMEHeader{"X-A": {"b"}}, Subscriber: models.Subscriber{Email: to}}); err != nil {
			t.Fatal(err)
		}
	}
	var got []models.Message
	if err := s.each(atts, func(m models.Message) error { got = append(got, m); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("%d messages", len(got))
	}
	for i, to := range []string{"1@example.com", "2@example.com", "3@example.com"} {
		m := got[i]
		if m.To[0] != to || m.Subject != "제목 "+to || string(m.Body) != "본문 "+to || m.Headers.Get("X-A") != "b" ||
			len(m.Attachments) != 1 || string(m.Attachments[0].Content) != "pdf" || m.Subscriber.Email != to {
			t.Fatalf("message %d: %+v", i, m)
		}
	}
	s.close()
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("spool file left: %v", err)
	}
	s.close()
}

// The size limit setting: a size in bytes, with or without separators; anything else is the default.
func TestMaxMessageBytesSetting(t *testing.T) {
	for in, want := range map[string]int64{
		"": 38_000_000, " ": 38_000_000, "38000000": 38_000_000, "1_000": 1000, "39,000,000": 39_000_000, "1": 1,
		"0": 38_000_000, "-5": 38_000_000, "abc": 38_000_000, "1e6": 38_000_000, "10MB": 38_000_000,
	} {
		if got := maxMessageBytes(in); got != want {
			t.Errorf("maxMessageBytes(%q) = %d, want %d", in, got, want)
		}
	}
}

// LST-126 approved design v1: sizes read in MB with one decimal; a size over the limit never reads
// as equal to it.
func TestSizeMB(t *testing.T) {
	for _, c := range []struct {
		size, limit int64
		want        [2]string
	}{
		{53_648_934, 38_000_000, [2]string{"53.6MB", "38.0MB"}},
		{40_231_596, 38_000_000, [2]string{"40.2MB", "38.0MB"}},
		{33_526_330, 38_000_000, [2]string{"33.5MB", "38.0MB"}},
		{38_000_000, 38_000_000, [2]string{"38.0MB", "38.0MB"}},
		{37_960_000, 38_000_000, [2]string{"38.0MB", "38.0MB"}},
		{38_040_000, 38_000_000, [2]string{"38.04MB", "38.00MB"}},
		{38_000_001, 38_000_000, [2]string{"38.000001MB", "38.000000MB"}},
		{38_050_000, 38_000_000, [2]string{"38.1MB", "38.0MB"}},
		{49_999, 100_000, [2]string{"0.0MB", "0.1MB"}},
		{1_234_567_890, 38_000_000, [2]string{"1,234.6MB", "38.0MB"}},
	} {
		s, l := sizeMB(c.size, c.limit)
		if s != c.want[0] || l != c.want[1] {
			t.Errorf("sizeMB(%d, %d) = %s, %s; want %v", c.size, c.limit, s, l, c.want)
		}
	}
}
