package manager

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/knadh/listmonk/models"
)

// NewCampaignMessage creates and returns a CampaignMessage that is made available
// to message templates while they're compiled. It represents a message from
// a campaign that's bound to a single Subscriber.
func (m *Manager) NewCampaignMessage(c *models.Campaign, s models.Subscriber) (CampaignMessage, error) {
	// AXM (LST-22): templates print attribute numbers as digits, not as 1.234567e+06.
	s.Attribs = models.PlainNumbers(s.Attribs)

	msg := CampaignMessage{
		Campaign:   c,
		Subscriber: s,

		subject:  c.Subject,
		from:     c.FromEmail,
		to:       s.Email,
		unsubURL: fmt.Sprintf(m.cfg.UnsubURL, c.UUID, s.UUID),
	}

	if err := msg.render(); err != nil {
		return msg, err
	}
	m.finishMessage(&msg, m.trackLink)

	return msg, nil
}

// finishMessage adds to a rendered message what the sender adds after the templates: the
// automatic tracking of a visual campaign and the business footer. AXM (LST-126): the size
// check finishes its message here too, with a trackLink that registers nothing.
func (m *Manager) finishMessage(msg *CampaignMessage, trackLink func(url, campUUID, subUUID string) string) {
	c := msg.Campaign
	m.trackVisualMessageWith(msg, trackLink)

	// Campaign previews, test sends and public message views use this same path.
	if c.Messenger == "email" || strings.HasPrefix(c.Messenger, "email-") {
		if c.ContentType == models.CampaignContentTypePlain {
			msg.body = appendTextFooter(msg.body, m.cfg.BusinessFooterText, m.cfg.BusinessFooterMarker)
		} else {
			msg.body = insertHTMLFooter(msg.body, m.cfg.BusinessFooterHTML, m.cfg.BusinessFooterMarker)
			// Preserve absent text parts, including empty strings and templates that render empty.
			if len(msg.altBody) > 0 {
				msg.altBody = appendTextFooter(msg.altBody, m.cfg.BusinessFooterText, m.cfg.BusinessFooterMarker)
			}
		}
	}
}

// render takes a Message, executes its pre-compiled Campaign.Tpl
// and applies the resultant bytes to Message.body to be used in messages.
func (m *CampaignMessage) render() error {
	out := bytes.Buffer{}

	// Render the subject if it's a template.
	if m.Campaign.SubjectTpl != nil {
		if err := m.Campaign.SubjectTpl.ExecuteTemplate(&out, models.ContentTpl, m); err != nil {
			// AXM (LST-127): which part failed, with the same text.
			return &RenderError{Part: AttribPartSubject, Err: err}
		}
		m.subject = out.String()
		out.Reset()
	}

	// Compile the main template.
	if err := m.Campaign.Tpl.ExecuteTemplate(&out, models.BaseTpl, m); err != nil {
		return &RenderError{Part: AttribPartBody, Err: err}
	}
	m.body = out.Bytes()

	// Is there an alt body?
	if m.Campaign.ContentType != models.CampaignContentTypePlain && m.Campaign.AltBody.Valid {
		if m.Campaign.AltBodyTpl != nil {
			b := bytes.Buffer{}
			if err := m.Campaign.AltBodyTpl.ExecuteTemplate(&b, models.ContentTpl, m); err != nil {
				return &RenderError{Part: AttribPartAltBody, Err: err}
			}
			m.altBody = b.Bytes()
		} else {
			m.altBody = []byte(m.Campaign.AltBody.String)
		}
	}

	// If there are templated headers, compile them.
	if m.Campaign.HeaderTpls == nil {
		m.headers = m.Campaign.Headers
	} else {
		hdrOut := bytes.Buffer{}
		m.headers = make(models.Headers, len(m.Campaign.Headers))
		for i, set := range m.Campaign.Headers {
			m.headers[i] = make(map[string]string, len(set))
			for hdr, val := range set {
				tpl := m.Campaign.HeaderTpls[i][hdr]
				if tpl == nil {
					m.headers[i][hdr] = val
					continue
				}
				hdrOut.Reset()
				if err := tpl.ExecuteTemplate(&hdrOut, models.ContentTpl, m); err != nil {
					return &RenderError{Part: AttribPartHeader, Header: hdr, Err: fmt.Errorf("error rendering header %q: %v", hdr, err)}
				}
				m.headers[i][hdr] = hdrOut.String()
			}
		}
	}

	return nil
}

// Subject returns a copy of the message subject
func (m *CampaignMessage) Subject() string {
	return m.subject
}

// Body returns a copy of the message body.
func (m *CampaignMessage) Body() []byte {
	out := make([]byte, len(m.body))
	copy(out, m.body)
	return out
}

// RewriteBody passes the rendered body and alt body through fn (AXM, LST-41: the test
// message of a sample subscriber gets its "view in browser" link pointed at the campaign).
func (m *CampaignMessage) RewriteBody(fn func([]byte) []byte) {
	m.body = fn(m.body)
	if m.altBody != nil {
		m.altBody = fn(m.altBody)
	}
}

// AltBody returns a copy of the message's alt body.
func (m *CampaignMessage) AltBody() []byte {
	out := make([]byte, len(m.altBody))
	copy(out, m.altBody)
	return out
}
