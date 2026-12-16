package email

import (
	"bytes"
	"errors"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-126): the size of a mail as the SMTP server gets it. SES takes a message of up to 40 MB
// (after base64) and refuses every recipient of a larger one; the campaign then ends "finished,
// sent 0". The sender, the pre-send checks and the test and transactional sends ask for the size
// here and refuse a mail over the limit before anything goes out.

// EncodedSize is the number of bytes the pool writes for an attachment of n bytes: base64, 57
// bytes to a line of 76 characters and CRLF (smtppool base64Wrap). Nothing for an empty one.
func EncodedSize(n int64) int64 {
	if n <= 0 {
		return 0
	}
	return 4*((n+2)/3) + 2*((n+56)/57)
}

// attachmentLen is the length of an attachment: its content, or the size a check read without
// the content (models.Attachment.Size).
func attachmentLen(a models.Attachment) int64 {
	if a.Content != nil {
		return int64(len(a.Content))
	}
	return a.Size
}

// MessageSize returns the size in bytes of m as it goes to the SMTP server: the headers (the
// server's, the message's, the SES tenant, Message-Id and Date), the MIME structure, the body and
// alt body as encoded, and the attachments base64 encoded. The mail is built by the code that
// Push uses, with the attachments left empty and their encoded size added (they are neither
// copied nor encoded). With several servers that may send it, the largest of their sizes.
//
// The size is the one of the data the SMTP server receives, without the dot-stuffing of the
// transfer, which the server takes off again.
func (e *Emailer) MessageSize(m models.Message) (int64, error) {
	servers := e.serversFor(m.From)
	if len(servers) == 0 {
		return 0, errors.New("no SMTP server to send the mail")
	}
	var files int64
	for _, a := range m.Attachments {
		files += EncodedSize(attachmentLen(a))
	}
	var most int64
	for _, srv := range servers {
		em := e.compose(srv, m, false)
		b, err := em.Bytes()
		if err != nil {
			return 0, err
		}
		n := int64(len(b))
		// The SMTP transfer ends the data on a line of its own: a mail that does not end with a
		// line break (a single part body) gets one.
		if !bytes.HasSuffix(b, []byte("\r\n")) {
			n += 2
		}
		most = max(most, n)
	}
	return most + files, nil
}

// sizeSlack is what MessageSizeAtMost adds for the parts that do not grow with the message:
// Date, Message-Id, MIME-Version, the boundaries and the part headers of the body.
const sizeSlack = 16 << 10

// MessageSizeAtMost is a bound that MessageSize(m) never exceeds, found without building the
// mail: the attachments as MessageSize counts them, and four bytes for every byte of the rest
// (quoted-printable and Q-encoding write at most three, plus their line breaks). The sender
// compares it with the limit for every message and builds the mail only when it may be over.
func (e *Emailer) MessageSizeAtMost(m models.Message) int64 {
	n := int64(sizeSlack)
	for _, a := range m.Attachments {
		n += EncodedSize(attachmentLen(a)) + 512
		for k, v := range a.Header {
			n += int64(len(k)) + 4
			for _, s := range v {
				n += 4 * int64(len(s))
			}
		}
		n += 4 * int64(len(a.Name))
	}
	text := len(m.From) + len(m.Subject) + len(m.Body) + len(m.AltBody) + len(m.AxmSESTenant)
	for _, s := range m.To {
		text += len(s) + 2
	}
	for k, v := range m.Headers {
		for _, s := range v {
			text += len(k) + len(s) + 4
		}
	}
	var srvHeaders int
	for _, srv := range e.serversFor(m.From) {
		h := 0
		for k, v := range srv.EmailHeaders {
			h += len(k) + len(v) + 4
		}
		srvHeaders = max(srvHeaders, h)
	}
	return n + 4*int64(text+srvHeaders)
}
