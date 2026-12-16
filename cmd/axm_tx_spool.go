package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/textproto"
	"os"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-126): a transactional request to several people is rendered and its size checked for
// every one of them before any message is sent. The rendered messages of a request with
// attachments wait in a file of their own (not in memory, where each would be held until the last
// is rendered), in order, and are sent from it without running the templates again. The
// attachments are kept once, in memory, and put on each message as it is sent.

// txSpooled is one rendered message in the spool, without its attachments.
type txSpooled struct {
	Subscriber  models.Subscriber    `json:"subscriber"`
	To          []string             `json:"to"`
	From        string               `json:"from"`
	Subject     string               `json:"subject"`
	ContentType string               `json:"content_type"`
	Messenger   string               `json:"messenger"`
	Body        []byte               `json:"body"`
	AltBody     []byte               `json:"altbody"`
	Headers     textproto.MIMEHeader `json:"headers"`
}

// txSpool is the file of one request. It is readable by the app's user only (os.CreateTemp) and
// removed by close, which every way out of the request calls.
type txSpool struct {
	f   *os.File
	w   *bufio.Writer
	enc *json.Encoder
	n   int
}

func newTxSpool() (*txSpool, error) {
	f, err := os.CreateTemp("", "listmonk-tx-*.jsonl")
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriterSize(f, 64<<10)
	return &txSpool{f: f, w: w, enc: json.NewEncoder(w)}, nil
}

// add writes a rendered message (its attachments are left out).
func (s *txSpool) add(m models.Message) error {
	s.n++
	return s.enc.Encode(txSpooled{
		Subscriber: m.Subscriber, To: m.To, From: m.From, Subject: m.Subject, ContentType: m.ContentType,
		Messenger: m.Messenger, Body: m.Body, AltBody: m.AltBody, Headers: m.Headers,
	})
}

// each reads the messages back in the order they were added, one at a time, puts the attachments
// on each and gives it to fn. It stops at the first error.
func (s *txSpool) each(atts []models.Attachment, fn func(models.Message) error) error {
	if err := s.w.Flush(); err != nil {
		return err
	}
	if _, err := s.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	dec := json.NewDecoder(bufio.NewReaderSize(s.f, 64<<10))
	for range s.n {
		var r txSpooled
		if err := dec.Decode(&r); err != nil {
			return err
		}
		if err := fn(models.Message{
			Subscriber: r.Subscriber, To: r.To, From: r.From, Subject: r.Subject, ContentType: r.ContentType,
			Messenger: r.Messenger, Body: r.Body, AltBody: r.AltBody, Headers: r.Headers, Attachments: atts,
		}); err != nil {
			return err
		}
	}
	return nil
}

// close closes and removes the file.
func (s *txSpool) close() {
	if s == nil || s.f == nil {
		return
	}
	name := s.f.Name()
	_ = s.f.Close()
	_ = os.Remove(name)
	s.f = nil
}
