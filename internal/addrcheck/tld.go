package addrcheck

import (
	_ "embed"
	"strings"
	"unicode"
)

// Two rules that look at the address alone and give no way round them (LST-103):
//
//   - the mailbox name (the part before @) must start with a letter or a digit and must not
//     end with a symbol: -abc@, ++@, kim-@ and ・abc@ cannot be a mailbox;
//   - the last label of the domain must be a top-level domain on the IANA list: kim@x.secrett,
//     kim@localhost and kim@x.test are refused. There is no setting that turns this off, and
//     the reserved names (test, example, invalid, localhost) are not exceptions: the test
//     addresses of this repository use a real top-level domain such as .example.net.
//
// iana_tlds.txt is the IANA list pinned at the version in its header. See FORK.md.
//
//go:embed iana_tlds.txt
var ianaRaw string

var ianaTLDs = func() map[string]struct{} {
	out := make(map[string]struct{}, 1500)
	for _, line := range strings.Split(ianaRaw, "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		if line == "" || line[0] == '#' {
			continue
		}
		out[line] = struct{}{}
	}
	return out
}()

// knownTLD reports whether the last label of the ASCII (punycode) domain is on the IANA list.
// A name of one label is its own top-level label.
func knownTLD(domain string) bool {
	if i := strings.LastIndexByte(domain, '.'); i >= 0 {
		domain = domain[i+1:]
	}
	_, ok := ianaTLDs[domain]
	return ok
}

// localIssue reports whether the mailbox name cannot belong to a mailbox: it must start with a
// letter or a digit (so one with no letter or digit at all fails too) and end with a letter, a
// digit or a combining mark (the vowel signs that close a word of Hindi or Thai are marks of
// category M and belong to the letter before them). Everything else is a symbol: - + . _ and
// also ・ or an emoji. The part after + is not cut off: -+news@ is as wrong as -news@.
func localIssue(local string) bool {
	rs := []rune(local)
	if len(rs) == 0 {
		return true
	}
	first, last := rs[0], rs[len(rs)-1]
	if !unicode.IsLetter(first) && !unicode.IsNumber(first) {
		return true
	}
	return !unicode.IsLetter(last) && !unicode.IsNumber(last) && !unicode.IsMark(last)
}

// SyntaxIssue is the part of the rules that no mailbox can get round: "local" for a mailbox
// name that cannot be one, "tld" for a domain whose last label is not an IANA top-level
// domain, "" for the rest. It does not look at the Gmail rules or at misspelled domains
// (an address that is added as blocklisted is held to this and nothing else), and it leaves a
// malformed address to the format check.
func SyntaxIssue(email string) string {
	r := Classify(email)
	if r.Format {
		return ""
	}
	local := r.Email[:strings.LastIndexByte(r.Email, '@')]
	switch {
	case localIssue(local):
		return ClassLocal
	case !r.Literal && !knownTLD(r.Domain):
		return ClassTLD
	}
	return ""
}
