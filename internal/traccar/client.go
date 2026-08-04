package traccar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// HTTPClient talks to Traccar's REST API (commands + device provisioning).
type HTTPClient struct {
	BaseURL string
	Token   string
	Client  *http.Client
}

func NewHTTPCommandClient(baseURL, token string) *HTTPClient {
	return &HTTPClient{
		BaseURL: stringsTrimRight(baseURL, "/"),
		Token:   token,
		Client:  &http.Client{Timeout: 15 * time.Second},
	}
}

// NewHTTPDeviceClient is an alias for callers that only need EnsureDevice.
func NewHTTPDeviceClient(baseURL, token string) *HTTPClient {
	return NewHTTPCommandClient(baseURL, token)
}

func (c *HTTPClient) SendCommand(ctx context.Context, traccarDeviceID string, commandType string, attrs map[string]any) (string, error) {
	if c.Token == "" {
		return "", fmt.Errorf("traccar api token not configured")
	}
	body := map[string]any{
		"deviceId":   jsonNumber(traccarDeviceID),
		"type":       commandType,
		"attributes": attrs,
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/commands/send", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	c.authorize(req)
	res, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("traccar command status %d", res.StatusCode)
	}
	var parsed struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(respBody, &parsed)
	if parsed.ID == 0 {
		return "", nil
	}
	return strconv.FormatInt(parsed.ID, 10), nil
}

// EnsureDevice finds or creates a Traccar device by uniqueId; returns the numeric Traccar id.
func (c *HTTPClient) EnsureDevice(ctx context.Context, uniqueID, name string) (string, error) {
	if c.Token == "" {
		return "", fmt.Errorf("traccar api token not configured")
	}
	if uniqueID == "" {
		return "", fmt.Errorf("uniqueId required")
	}
	if name == "" {
		name = uniqueID
	}

	existing, err := c.findDeviceByUniqueID(ctx, uniqueID)
	if err != nil {
		return "", err
	}
	if existing != "" {
		return existing, nil
	}

	body, _ := json.Marshal(map[string]any{
		"name":     name,
		"uniqueId": uniqueID,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/devices", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	c.authorize(req)
	res, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		// Race: another process created it — re-list.
		if id, findErr := c.findDeviceByUniqueID(ctx, uniqueID); findErr == nil && id != "" {
			return id, nil
		}
		return "", fmt.Errorf("traccar create device status %d: %s", res.StatusCode, string(raw))
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		return "", err
	}
	if created.ID == 0 {
		return "", fmt.Errorf("traccar create device returned empty id")
	}
	return strconv.FormatInt(created.ID, 10), nil
}

func (c *HTTPClient) findDeviceByUniqueID(ctx context.Context, uniqueID string) (string, error) {
	// Filter server-side — unfiltered GET /api/devices dumps the full fleet and
	// hammers Traccar when seed/simulate EnsureDevice's thousands of devices.
	q := url.Values{"uniqueId": {uniqueID}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/devices?"+q, nil)
	if err != nil {
		return "", err
	}
	c.authorize(req)
	res, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("traccar list devices status %d", res.StatusCode)
	}
	var devices []struct {
		ID       int64  `json:"id"`
		UniqueID string `json:"uniqueId"`
	}
	if err := json.Unmarshal(raw, &devices); err != nil {
		return "", err
	}
	for _, d := range devices {
		if d.UniqueID == uniqueID && d.ID != 0 {
			return strconv.FormatInt(d.ID, 10), nil
		}
	}
	return "", nil
}

func (c *HTTPClient) authorize(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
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
