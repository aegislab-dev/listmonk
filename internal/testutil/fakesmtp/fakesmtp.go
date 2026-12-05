// Package fakesmtp is a minimal SMTP server for tests (AXM, LST-108): it takes mail on a
// local port without TLS or authentication and hands the raw DATA of each mail to the test.
package fakesmtp

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
)

// Server is a running fake SMTP server.
type Server struct {
	ln   net.Listener
	mu   sync.Mutex
	mail []string
	// Host and Port are where to point the SMTP client.
	Host string
	Port int
}

// New starts a server on 127.0.0.1 with a free port and stops it when the test ends.
func New(t testing.TB) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	s := &Server{ln: ln, Host: "127.0.0.1", Port: addr.Port}
	go s.serve()
	t.Cleanup(func() { ln.Close() })
	return s
}

// Mails returns the DATA of every mail received so far, in order.
func (s *Server) Mails() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.mail...)
}

// Reset forgets the mails received so far.
func (s *Server) Reset() {
	s.mu.Lock()
	s.mail = nil
	s.mu.Unlock()
}

func (s *Server) serve() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(c)
	}
}

func (s *Server) handle(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := func(line string) { c.Write([]byte(line + "\r\n")) }
	w("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			w("250-fake")
			w("250 8BITMIME")
		case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"), strings.HasPrefix(cmd, "RSET"), strings.HasPrefix(cmd, "NOOP"):
			w("250 OK")
		case strings.HasPrefix(cmd, "DATA"):
			w("354 go ahead")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" || l == ".\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			s.mu.Lock()
			s.mail = append(s.mail, b.String())
			s.mu.Unlock()
			w("250 OK")
		case strings.HasPrefix(cmd, "QUIT"):
			w("221 bye")
			return
		default:
			w("250 OK")
		}
	}
}
