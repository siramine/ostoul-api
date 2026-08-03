package smtpmail

import (
	"context"
	"fmt"
	"net/smtp"
	"strings"
)

// Sender delivers email via SMTP (Resend/Postmark/SES relays and Mailhog).
type Sender struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

func (s *Sender) SendEmail(ctx context.Context, to, subject, body string) error {
	return s.send(ctx, to, subject, body, "text/plain; charset=UTF-8")
}

// SendHTML delivers an HTML email body.
func (s *Sender) SendHTML(ctx context.Context, to, subject, html string) error {
	return s.send(ctx, to, subject, html, "text/html; charset=UTF-8")
}

func (s *Sender) send(_ context.Context, to, subject, body, contentType string) error {
	if s == nil || strings.TrimSpace(s.Host) == "" || strings.TrimSpace(s.From) == "" {
		return fmt.Errorf("smtp not configured")
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("email recipient required")
	}
	port := s.Port
	if port <= 0 {
		port = 587
	}
	addr := fmt.Sprintf("%s:%d", s.Host, port)
	var auth smtp.Auth
	if s.Username != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
	}
	msg := []byte(fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n%s",
		s.From, to, sanitizeHeader(subject), contentType, body,
	))
	return smtp.SendMail(addr, auth, s.From, []string{to}, msg)
}

func sanitizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}
