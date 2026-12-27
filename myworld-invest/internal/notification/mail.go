package notification

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

// Mailer is EmailNotificationService: HTML mail over SMTP with STARTTLS. Failures are logged
// and swallowed, as in Java. Java sent a multipart/mixed message with one HTML part; this sends
// the HTML part alone, which mail clients show the same way.
type Mailer struct {
	host, port, username, password, from string
}

func NewMailer(host, port, username, password, from string) *Mailer {
	return &Mailer{host: host, port: port, username: username, password: password, from: from}
}

func (m *Mailer) Send(ctx context.Context, to, subject, html string) {
	if err := m.send(to, subject, html); err != nil {
		slog.ErrorContext(ctx, "[EmailNotificationService] 이메일 발송 실패", "error", logsafe.Error(err))
		return
	}
	slog.InfoContext(ctx, "[EmailNotificationService] 이메일 발송 완료")
}

// Message builds the RFC 5322 message: UTF-8 subject, base64 HTML body.
func Message(from, to, subject, html string, now time.Time) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n", from, to,
		mime.BEncoding.Encode("UTF-8", subject), now.Format(time.RFC1123Z))
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(html))
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return []byte(b.String())
}

func (m *Mailer) send(to, subject, html string) error {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(m.host, m.port), 30*time.Second)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = c.Close() }()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if m.username != "" {
		if err := c.Auth(smtp.PlainAuth("", m.username, m.password, m.host)); err != nil {
			return err
		}
	}
	if err := c.Mail(m.from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(Message(m.from, to, subject, html, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
