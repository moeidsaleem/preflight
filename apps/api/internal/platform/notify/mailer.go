package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Mail is one outgoing email.
type Mail struct {
	From, To, ToName, Subject, Text, HTML string
	Headers                               map[string]string
}

type Mailer interface {
	Send(ctx context.Context, m Mail) error
}

// SMTPMailer sends via net/smtp (Mailpit in the demo; STARTTLS and PLAIN auth are used when the server offers them and credentials are set).
type SMTPMailer struct {
	Addr     string // host:port
	Username string
	Password string
	Timeout  time.Duration
}

func (s SMTPMailer) Send(ctx context.Context, m Mail) error {
	if s.Addr == "" {
		return fmt.Errorf("smtp not configured")
	}
	msg, err := BuildMIME(m, time.Now())
	if err != nil {
		return err
	}
	host, _, _ := net.SplitHostPort(s.Addr)
	var auth smtp.Auth
	if s.Username != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, host)
	}
	timeout := s.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	done := make(chan error, 1)
	go func() { done <- smtp.SendMail(s.Addr, auth, bareAddr(m.From), []string{m.To}, msg) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(timeout):
		return fmt.Errorf("smtp send timed out after %s", timeout)
	}
}

func bareAddr(a string) string {
	if i := strings.LastIndex(a, "<"); i >= 0 {
		return strings.TrimSuffix(a[i+1:], ">")
	}
	return a
}

// BuildMIME builds a multipart/alternative message (text first, HTML preferred).
func BuildMIME(m Mail, now time.Time) ([]byte, error) {
	var idb [12]byte
	_, _ = rand.Read(idb[:])
	boundary := "pf-" + hex.EncodeToString(idb[:])
	domain := "preflight.local"
	if i := strings.LastIndex(bareAddr(m.From), "@"); i >= 0 {
		domain = bareAddr(m.From)[i+1:]
	}
	to := m.To
	if m.ToName != "" {
		to = mime.QEncoding.Encode("utf-8", m.ToName) + " <" + m.To + ">"
	}
	var b bytes.Buffer
	w := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	w("From", m.From)
	w("To", to)
	w("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	w("Date", now.UTC().Format(time.RFC1123Z))
	w("Message-ID", "<"+hex.EncodeToString(idb[:])+"@"+domain+">")
	w("MIME-Version", "1.0")
	w("Auto-Submitted", "auto-generated")
	for k, v := range m.Headers {
		w(k, v)
	}
	w("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	part := func(ct, body string) {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, ct)
		qp := quotedprintable.NewWriter(&b)
		_, _ = qp.Write([]byte(body))
		_ = qp.Close()
		b.WriteString("\r\n")
	}
	part("text/plain", m.Text)
	part("text/html", m.HTML)
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes(), nil
}
