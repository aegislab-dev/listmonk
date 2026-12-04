package utils

import (
	"crypto/rand"
	"errors"
	"net/mail"
	"net/url"
	"path"
	"strings"
)

// ErrInvalidEmail is returned by SanitizeEmail for malformed input.
var ErrInvalidEmail = errors.New("invalid e-mail address")

// ValidateEmail reports whether s is a correctly formed bare e-mail address
// (no display name component).
func ValidateEmail(s string) bool {
	_, err := SanitizeEmail(s)
	return err == nil
}

// invisible are the characters that cannot be seen and are never part of an address: the byte
// order mark, the zero-width space and joiners, and the word joiner. A spreadsheet or a web page
// puts them in an address that is copied from it.
const invisible = "\uFEFF\u200B\u200C\u200D\u2060"

// StripInvisible removes the invisible characters from an address wherever they are (LST-103).
// It is the one cleaning that every way a subscriber comes in applies before the address is
// judged and stored (the file import, adding or editing one subscriber, the public form), so
// that the same text is the same address everywhere and one way in never meets another
// subscriber's address that the others would not. The column mapping screen
// (frontend/src/lib/csv-import.js cleanEmail) removes the same set.
func StripInvisible(s string) string {
	if !strings.ContainsAny(s, invisible) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(invisible, r) {
			return -1
		}
		return r
	}, s)
}

// SanitizeEmail trims, lowercases, and validates s as a bare e-mail address
// (no display name) and returns the canonical form. Returns ErrInvalidEmail
// for anything `mail.ParseAddress` rejects or for input with a display name.
func SanitizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	em, err := mail.ParseAddress(s)
	if err != nil || em.Address != s {
		return "", ErrInvalidEmail
	}
	return em.Address, nil
}

// ParseEmailAddress extracts the lowercased bare address from an RFC 5322
// "From"-style header value, accepting both bare addresses ("a@b.com") and
// the display-name form ("Name <a@b.com>"). Returns "" if unparseable.
func ParseEmailAddress(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	em, err := mail.ParseAddress(s)
	if err != nil {
		return ""
	}
	return strings.ToLower(em.Address)
}

// GenerateRandomString generates a cryptographically random, alphanumeric string of length n.
func GenerateRandomString(n int) (string, error) {
	const dictionary = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	var bytes = make([]byte, n)

	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	for k, v := range bytes {
		bytes[k] = dictionary[v%byte(len(dictionary))]
	}

	return string(bytes), nil
}

// SanitizeURI takes a URL or URI, removes the domain from it, returns only the URI
// (the cleaned path and, as in the URL given, its query string; LST-36: a link such as
// /admin/campaigns/analytics?id=52 must still show the campaign after the login redirect).
// This is used for cleaning "next" redirect URLs/URIs to prevent open redirects: the
// host is dropped and the path stays one path on this site, whatever the query holds.
func SanitizeURI(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return "/"
	}

	p, err := url.Parse(u)
	if err != nil || strings.Contains(p.Path, "..") {
		return "/"
	}

	out := path.Clean(p.Path)
	if p.Path != "" && p.RawQuery != "" {
		out += "?" + p.RawQuery
	}
	return out
}
