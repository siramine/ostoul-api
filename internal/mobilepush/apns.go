package mobilepush

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// APNsSender delivers via APNs HTTP/2 token authentication (.p8).
type APNsSender struct {
	KeyID      string
	TeamID     string
	Key        *ecdsa.PrivateKey
	Production bool
	// Topics maps app_id → APNs topic (bundle id).
	Topics     map[string]string
	HTTPClient *http.Client
	BaseURL    string // override for tests

	mu    sync.Mutex
	jwt   string
	expiry time.Time
}

func (s *APNsSender) Send(ctx context.Context, tokens []DeviceToken, title, body string, data map[string]string) error {
	if s == nil || s.Key == nil || strings.TrimSpace(s.KeyID) == "" || strings.TrimSpace(s.TeamID) == "" {
		return nil
	}
	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	bearer, err := s.bearer()
	if err != nil {
		return err
	}
	base := s.BaseURL
	if base == "" {
		if s.Production {
			base = "https://api.push.apple.com"
		} else {
			base = "https://api.sandbox.push.apple.com"
		}
	}
	payload := map[string]any{
		"aps": map[string]any{
			"alert": map[string]string{"title": title, "body": body},
			"sound": "default",
		},
	}
	for k, v := range data {
		payload[k] = v
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var firstErr error
	for _, t := range tokens {
		device := strings.TrimSpace(t.Token)
		if device == "" {
			continue
		}
		topic := s.topicFor(t.AppID)
		if topic == "" {
			if firstErr == nil {
				firstErr = fmt.Errorf("apns: no topic for app_id %q", t.AppID)
			}
			continue
		}
		url := strings.TrimRight(base, "/") + "/3/device/" + device
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("authorization", "bearer "+bearer)
		req.Header.Set("apns-topic", topic)
		req.Header.Set("apns-push-type", "alert")
		req.Header.Set("apns-priority", "10")
		req.Header.Set("content-type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			if firstErr == nil {
				firstErr = fmt.Errorf("apns: status %d", resp.StatusCode)
			}
		}
	}
	return firstErr
}

func (s *APNsSender) topicFor(appID string) string {
	if s.Topics == nil {
		return ""
	}
	return strings.TrimSpace(s.Topics[appID])
}

func (s *APNsSender) bearer() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jwt != "" && time.Now().Before(s.expiry.Add(-60*time.Second)) {
		return s.jwt, nil
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": s.TeamID,
		"iat": now.Unix(),
	})
	token.Header["kid"] = s.KeyID
	signed, err := token.SignedString(s.Key)
	if err != nil {
		return "", err
	}
	s.jwt = signed
	s.expiry = now.Add(50 * time.Minute)
	return s.jwt, nil
}
