package twilio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Sender delivers SMS via Twilio Messages API.
type Sender struct {
	AccountSID string
	AuthToken  string
	From       string
	HTTP       *http.Client
	BaseURL    string // optional override for tests
}

func (s *Sender) SendSMS(ctx context.Context, to, body string) error {
	if s == nil || strings.TrimSpace(s.AccountSID) == "" || strings.TrimSpace(s.AuthToken) == "" || strings.TrimSpace(s.From) == "" {
		return fmt.Errorf("twilio not configured")
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("sms recipient required")
	}
	base := s.BaseURL
	if base == "" {
		base = "https://api.twilio.com"
	}
	endpoint := fmt.Sprintf("%s/2010-04-01/Accounts/%s/Messages.json",
		strings.TrimRight(base, "/"), url.PathEscape(s.AccountSID))
	form := url.Values{}
	form.Set("To", to)
	form.Set("From", s.From)
	form.Set("Body", body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(s.AccountSID, s.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := s.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	var payload struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &payload)
	if payload.Message != "" {
		return fmt.Errorf("twilio %d: %s", res.StatusCode, payload.Message)
	}
	return fmt.Errorf("twilio %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
}
