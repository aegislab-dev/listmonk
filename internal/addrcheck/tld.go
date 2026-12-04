package addrcheck

import (
	_ "embed"
	"strings"
	"unicode"

	"github.com/knadh/listmonk/internal/utils"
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
// category M and belong to the letter before them; a mark that follows a symbol does not make it
// a letter). Everything else is a symbol: - + . _ and
// also ・ or an emoji. The part after + is not cut off: -+news@ is as wrong as -news@.
func localIssue(local string) bool {
	rs := []rune(local)
	if len(rs) == 0 {
		return true
	}
	if !unicode.IsLetter(rs[0]) && !unicode.IsNumber(rs[0]) {
		return true
	}
	// A combining mark belongs to the character before it: the end of the name is the last
	// character that is not a mark, so a symbol with a mark on it (abc-U+0301) is still a symbol.
	i := len(rs) - 1
	for i > 0 && unicode.IsMark(rs[i]) {
		i--
	}
	return !unicode.IsLetter(rs[i]) && !unicode.IsNumber(rs[i])
}

// SyntaxIssue is the part of the rules that no mailbox can get round: "local" for a mailbox
// name that cannot be one, "tld" for a domain whose last label is not an IANA top-level
// domain, "" for the rest. It does not look at the Gmail rules or at misspelled domains
// (an address that is added as blocklisted is held to this and nothing else). An address that
// listmonk cannot read at all is left to the format check; one whose domain has a bad label
// (-mx.secrett, foo_bar.secrett) is still held to the mailbox and top-level domain rules, since
// the blocklist import does not run the label check and would otherwise store it.
func SyntaxIssue(email string) string {
	clean, err := utils.SanitizeEmail(email)
	if err != nil {
		return ""
	}
	at := strings.LastIndexByte(clean, '@')
	local, host := clean[:at], clean[at+1:]
	switch {
	case localIssue(local):
		return ClassLocal
	case strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]"):
		return ""
	case !knownTLD(asciiDomain(host)):
		return ClassTLD
	}
	return ""
}
