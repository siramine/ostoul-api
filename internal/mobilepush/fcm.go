package mobilepush

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// FCMSender delivers via FCM HTTP v1 using a service-account JWT.
type FCMSender struct {
	ProjectID    string
	ClientEmail  string
	PrivateKey   *rsa.PrivateKey
	HTTPClient   *http.Client
	TokenURL     string // override for tests; default Google OAuth token endpoint
	SendURLFmt   string // override for tests; default FCM v1 URL with %s = project

	mu          sync.Mutex
	accessToken string
	expiry      time.Time
}

func (s *FCMSender) Send(ctx context.Context, tokens []DeviceToken, title, body string, data map[string]string) error {
	if s == nil || s.PrivateKey == nil || strings.TrimSpace(s.ProjectID) == "" || strings.TrimSpace(s.ClientEmail) == "" {
		return nil
	}
	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	at, err := s.bearer(ctx, client)
	if err != nil {
		return err
	}
	sendFmt := s.SendURLFmt
	if sendFmt == "" {
		sendFmt = "https://fcm.googleapis.com/v1/projects/%s/messages:send"
	}
	url := fmt.Sprintf(sendFmt, s.ProjectID)
	var firstErr error
	for _, t := range tokens {
		tok := strings.TrimSpace(t.Token)
		if tok == "" {
			continue
		}
		payload := map[string]any{
			"message": map[string]any{
				"token": tok,
				"notification": map[string]string{
					"title": title,
					"body":  body,
				},
				"data": stringMap(data),
			},
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("Content-Type", "application/json")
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
				firstErr = fmt.Errorf("fcm: status %d", resp.StatusCode)
			}
		}
	}
	return firstErr
}

func (s *FCMSender) bearer(ctx context.Context, client *http.Client) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.accessToken != "" && time.Now().Before(s.expiry.Add(-60*time.Second)) {
		return s.accessToken, nil
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":   s.ClientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   "https://oauth2.googleapis.com/token",
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(s.PrivateKey)
	if err != nil {
		return "", err
	}
	tokenURL := s.TokenURL
	if tokenURL == "" {
		tokenURL = "https://oauth2.googleapis.com/token"
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", signed)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("fcm oauth: status %d", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("fcm oauth: empty access_token")
	}
	exp := time.Hour
	if out.ExpiresIn > 0 {
		exp = time.Duration(out.ExpiresIn) * time.Second
	}
	s.accessToken = out.AccessToken
	s.expiry = time.Now().Add(exp)
	return s.accessToken, nil
}

func stringMap(in map[string]string) map[string]string {
	if in == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
