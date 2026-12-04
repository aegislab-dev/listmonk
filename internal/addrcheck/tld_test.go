package addrcheck

import (
	"reflect"
	"testing"
)

// The mailbox name must start with a letter or a digit and must not end with a symbol (LST-103).
func TestLocalPartSymbols(t *testing.T) {
	for _, e := range []string{
		"-abc@icloud.com", "abc-@icloud.com", "_kim@company.com", "kim_@company.com", "+kim@company.com", "kim+@company.com",
		"-@a6.nyc", "++@brunaa.com", "-+news@company.com",
		"・abc@company.com", "abc・@company.com", // U+30FB KATAKANA MIDDLE DOT: a symbol of category Po
		"😀@company.com", "abc😀@company.com",
		"-x@[192.0.2.1]",
		"abc-\u0301@example.net", "abc-\u0301\u0323@example.net", // a mark on a symbol does not make it a letter
	} {
		r := Classify(e)
		if r.Format || !r.Local {
			t.Errorf("%s: format=%v local=%v, want a local refusal", e, r.Format, r.Local)
		}
		if got := SyntaxIssue(e); got != ClassLocal {
			t.Errorf("%s: SyntaxIssue %q", e, got)
		}
		if reason, _ := Rules(e); reason != ClassLocal {
			t.Errorf("%s: Rules %q", e, reason)
		}
	}
	// Names that are real mailboxes are not touched.
	for _, e := range []string{
		"kim+news@company.com", "john_smith@company.com", "a-b.c@company.co.kr", "a@x.com", "1@x.com",
		"홍길동@company.co.kr", "नमस्ते@example.com", "o'brien@company.ie", "kim.lee+x@hotmail.com",
		"johnsmith+a_b-c@gmail.com", "kim+news-@company.com" /* the tag is part of the name: ends with a symbol */, "ab_c@company.com",
	} {
		r := Classify(e)
		want := e == "kim+news-@company.com"
		if r.Format || r.Local != want {
			t.Errorf("%s: format=%v local=%v, want local=%v", e, r.Format, r.Local, want)
		}
	}
	// The Gmail rule says it first; the mailbox name rule does not count the same fault twice.
	r := Classify("-johnsmith@gmail.com")
	if !r.Provider || r.Local {
		t.Errorf("provider=%v local=%v", r.Provider, r.Local)
	}
	if got := SyntaxIssue("-johnsmith@gmail.com"); got != ClassLocal {
		t.Errorf("SyntaxIssue of a Gmail name %q", got)
	}
	// Both rules can hold at once; the reason is the first.
	r = Classify("++@brunaa.secrett")
	if !r.Local || !r.TLD {
		t.Errorf("local=%v tld=%v", r.Local, r.TLD)
	}
	if reason, _ := Rules("++@brunaa.secrett"); reason != ClassLocal {
		t.Errorf("reason %q", reason)
	}
	// A corrected domain that would still be refused is not suggested (-abc@gmail.con).
	r = Classify("-abc@gmail.con")
	if r.Typo || r.Suggest != "" || !r.Local || !r.TLD {
		t.Errorf("typo=%v suggest=%q local=%v tld=%v", r.Typo, r.Suggest, r.Local, r.TLD)
	}
	if reason, suggest := Rules("-abc@gmail.con"); reason != ClassLocal || suggest != "" {
		t.Errorf("Rules %q %q", reason, suggest)
	}
}

// The last label of the domain must be on the IANA list (LST-103).
func TestUnknownTLD(t *testing.T) {
	for _, e := range []string{
		"kim@brunaa.secrett", "kim@con", "kim@x.local", "kim@x.internal", "kim@x.c", "a@x.test", "a@x.example",
		"a@x.invalid", "kim@localhost", "a@x.TEST",
	} {
		r := Classify(e)
		if r.Format || !r.TLD {
			t.Errorf("%s: format=%v tld=%v, want a tld refusal", e, r.Format, r.TLD)
		}
		if got := SyntaxIssue(e); got != ClassTLD {
			t.Errorf("%s: SyntaxIssue %q", e, got)
		}
		if reason, _ := Rules(e); reason != ClassTLD {
			t.Errorf("%s: Rules %q", e, reason)
		}
	}
	for _, e := range []string{
		"kim@a6.nyc", "a@xn--bj0bj06e.kr", "a@한글.kr", "a@도메인.한국", "a@x.io", "a@x.ai", "a@X.COM",
		"a@ok.test.example.net", "kim@[192.0.2.1]",
	} {
		r := Classify(e)
		if r.Format || r.TLD || r.Local {
			t.Errorf("%s: format=%v tld=%v local=%v", e, r.Format, r.TLD, r.Local)
		}
		if got := SyntaxIssue(e); got != "" {
			t.Errorf("%s: SyntaxIssue %q", e, got)
		}
	}
	// A dot at the end is a malformed address, not a top-level domain without a name.
	if r := Classify("a@x.com."); !r.Format || r.TLD {
		t.Errorf("a@x.com.: format=%v tld=%v", r.Format, r.TLD)
	}
	if got := SyntaxIssue("not-an-address"); got != "" {
		t.Errorf("SyntaxIssue of a malformed address %q", got)
	}
	// A bad domain label does not hide the two rules: a blocklist import has no label check, so
	// these are refused here or they are stored (-abc@-mx.secrett and the like).
	for e, want := range map[string]string{
		"-abc@-mx.secrett": ClassLocal, "kim@-host.secrett": ClassTLD, "kim@foo_bar.secrett": ClassTLD,
		"normal@brunaa.secrett": ClassTLD, "kim@foo_bar.com": "", "kim@-host.com": "",
	} {
		if got := SyntaxIssue(e); got != want {
			t.Errorf("%s: SyntaxIssue %q, want %q", e, got, want)
		}
	}
	// A misspelled domain is a typo with its suggestion, not a missing top-level domain.
	r := Classify("kim@company.con")
	if !r.Typo || r.TLD || r.Suggest != "kim@company.com" {
		t.Errorf("typo=%v tld=%v suggest=%q", r.Typo, r.TLD, r.Suggest)
	}
	if got := SyntaxIssue("kim@company.con"); got != ClassTLD {
		t.Errorf("SyntaxIssue %q", got)
	}
	// The role warning and the typo of a role address are kept as they were.
	if r := Classify("info@gmail.con"); !r.Typo || !r.Role || r.TLD {
		t.Errorf("info@gmail.con: %+v", r)
	}
	if got := (Verdict{Result: Classify("info@gmail.con")}).Classes(); !reflect.DeepEqual(got, []string{ClassTypo, ClassRole}) {
		t.Errorf("classes %v", got)
	}
}

func TestIANAListIsLoaded(t *testing.T) {
	if len(ianaTLDs) < 1000 {
		t.Fatalf("%d top-level domains", len(ianaTLDs))
	}
	for _, in := range []string{"com", "nyc", "xn--3e0b707e", "kr", "io"} {
		if _, ok := ianaTLDs[in]; !ok {
			t.Errorf("%s is not on the list", in)
		}
	}
	for _, out := range []string{"test", "secrett", "example", "invalid", "localhost", "local", "internal", ""} {
		if _, ok := ianaTLDs[out]; ok {
			t.Errorf("%q is on the list", out)
		}
	}
}

// What the panels count: a refused name or top-level domain is a confirmed fault, in its own class.
func TestLocalAndTLDClasses(t *testing.T) {
	v := Verdict{Result: Classify("++@brunaa.secrett"), Status: StatusDead}
	if !v.Confirmed() || !reflect.DeepEqual(v.Classes(), []string{ClassLocal, ClassTLD, ClassDead}) {
		t.Errorf("classes %v confirmed %v", v.Classes(), v.Confirmed())
	}
	s := Summarize([]Verdict{v, {Result: Classify("kim+news@example.com")}}, nil, nil, false)
	if s.Confirmed != 1 || s.Classes[ClassLocal].Count != 1 || s.Classes[ClassTLD].Count != 1 {
		t.Errorf("summary %+v", s)
	}
}
