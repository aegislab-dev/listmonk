package email

import (
	"log"
	"net/textproto"
	"regexp"
	"strings"
	"sync"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-108): the headers of a mail are put together here and nowhere else, so the rules about the
// SES tenant header and about headers that cannot be sent hold for every mail.

const (
	// hdrSESTenant and hdrSESConfigSet are the SES headers that the tenant feature owns.
	hdrSESTenant    = "X-SES-TENANT"
	hdrSESConfigSet = "X-SES-CONFIGURATION-SET"
)

var (
	// reFieldName is a header field name (RFC 5322): printable ASCII except the colon, not empty.
	reFieldName = regexp.MustCompile(`^[\x21-\x39\x3b-\x7e]+$`)
	// reTenant is the name of an SES tenant: 1-64 letters, digits, hyphens and underscores.
	reTenant = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// axmBuildHeaders puts the headers of one mail together, in this order:
//
//  1. The headers of the SMTP server. One that sets X-SES-TENANT is left out: the tenant is the
//     campaign's, and with the feature off the mail must go out for the account.
//  2. The headers of the message. On a campaign message the SES tenant and configuration set headers
//     are left out (the campaign's own headers cannot choose or replace them). A transactional
//     message or a system mail keeps its headers as before: they replace the server's.
//  3. Every header whose name is not a header field name, or whose value has a line break, is left
//     out of every mail (the pool writes names and some values as they are, so they would break the
//     message or add headers).
//  4. m.AxmSESTenant, if it is a valid tenant name, is set last.
func axmBuildHeaders(srv *Server, m models.Message) textproto.MIMEHeader {
	h := textproto.MIMEHeader{}
	for k, v := range srv.EmailHeaders {
		if textproto.CanonicalMIMEHeaderKey(k) == "X-Ses-Tenant" {
			continue
		}
		h.Set(k, v)
	}

	campaign := m.Campaign != nil
	for k, v := range m.Headers {
		if len(v) == 0 {
			continue
		}
		if campaign {
			switch textproto.CanonicalMIMEHeaderKey(k) {
			case "X-Ses-Tenant", "X-Ses-Configuration-Set":
				continue
			}
		}
		h.Set(k, v[0])
	}

	// A name or a value that cannot go on the wire as it is.
	for k, v := range h {
		bad := !reFieldName.MatchString(k)
		for _, s := range v {
			if strings.ContainsAny(s, "\r\n") {
				bad = true
			}
		}
		if bad {
			delete(h, k)
			warnOnce("header:"+k, "a mail header was left out: %q is not a valid header", k)
		}
	}

	if t := m.AxmSESTenant; t != "" {
		if reTenant.MatchString(t) {
			h.Set(hdrSESTenant, t)
		} else {
			warnOnce("tenant:"+t, "the SES tenant %q is not a valid tenant name, it was not set", t)
		}
	}
	return h
}

// warned remembers what was logged, so that a header that is wrong on every message of a campaign is
// logged once and not a million times.
var warned sync.Map

func warnOnce(key, format string, args ...any) {
	if _, seen := warned.LoadOrStore(key, true); !seen {
		log.Printf(format, args...)
	}
}
