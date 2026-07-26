package traccar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// HTTPCommandClient sends commands to Traccar's REST API.
type HTTPCommandClient struct {
	BaseURL string
	Token   string
	Client  *http.Client
}

func NewHTTPCommandClient(baseURL, token string) *HTTPCommandClient {
	return &HTTPCommandClient{
		BaseURL: stringsTrimRight(baseURL, "/"),
		Token:   token,
		Client:  &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *HTTPCommandClient) SendCommand(ctx context.Context, traccarDeviceID string, commandType string, attrs map[string]any) error {
	if c.Token == "" {
		return fmt.Errorf("traccar api token not configured")
	}
	body := map[string]any{
		"deviceId": jsonNumber(traccarDeviceID),
		"type":     commandType,
		"attributes": attrs,
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/commands/send", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("traccar command status %d", res.StatusCode)
	}
	return nil
}

func stringsTrimRight(s, cut string) string {
	for len(s) > 0 && stringsHasSuffix(s, cut) {
		s = s[:len(s)-len(cut)]
	}
	return s
}

func stringsHasSuffix(s, suf string) bool {
	return len(s) >= len(suf) && s[len(s)-len(suf):] == suf
}

func jsonNumber(s string) any {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return s
		}
		n = n*10 + int64(c-'0')
	}
	return n
}
