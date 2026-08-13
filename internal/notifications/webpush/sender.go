package webpush

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	webpushlib "github.com/SherClockHolmes/webpush-go"
)

// Sender delivers Web Push notifications via VAPID.
type Sender struct {
	VAPIDPublic  string
	VAPIDPrivate string
	Subject      string
	HTTPClient   *http.Client
	// OnGone is called when a subscription returns 404/410 (optional prune hook).
	OnGone func(ctx context.Context, endpoint string)
}

func (s *Sender) PublicKey() string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(s.VAPIDPublic)
}

func (s *Sender) SendWebPush(ctx context.Context, endpoint, p256dh, auth, title, body string) error {
	if s == nil || strings.TrimSpace(s.VAPIDPublic) == "" || strings.TrimSpace(s.VAPIDPrivate) == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]string{"title": title, "body": body})
	if err != nil {
		return err
	}
	sub := &webpushlib.Subscription{
		Endpoint: endpoint,
		Keys: webpushlib.Keys{
			P256dh: p256dh,
			Auth:   auth,
		},
	}
	subject := strings.TrimSpace(s.Subject)
	if subject == "" {
		subject = "mailto:ops@ostoul.com"
	}
	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := webpushlib.SendNotificationWithContext(ctx, payload, sub, &webpushlib.Options{
		Subscriber:      subject,
		VAPIDPublicKey:  s.VAPIDPublic,
		VAPIDPrivateKey: s.VAPIDPrivate,
		TTL:             60,
		HTTPClient:      client,
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		if s.OnGone != nil {
			s.OnGone(ctx, endpoint)
		}
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("webpush: unexpected status")
	}
	return nil
}
