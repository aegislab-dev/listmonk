package utils

import "testing"

func TestStripInvisible(t *testing.T) {
	for in, want := range map[string]string{
		"kim@example.com":             "kim@example.com",
		"kim\u200b@example.com":       "kim@example.com",
		"\ufeffkim@example.com":       "kim@example.com",
		"k\u2060im@exam\u200cple.com": "kim@example.com",
		"kim@example.com\u200d":       "kim@example.com",
		"홍길동@example.com":             "홍길동@example.com",
		"":                            "",
		"\u200b":                      "",
	} {
		if got := StripInvisible(in); got != want {
			t.Errorf("StripInvisible(%q) = %q, want %q", in, got, want)
		}
	}
}
