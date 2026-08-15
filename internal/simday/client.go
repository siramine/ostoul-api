package simday

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

// Client is an authenticated Ostoul HTTP API client (real login path).
type Client struct {
	Base   string
	Log    *slog.Logger
	Actor  string
	http   *http.Client
	token  string
	email  string
	pass   string
}

// Login performs POST /api/v1/auth/login.
func (c *Client) Login(ctx context.Context, email, password string) error {
	c.email, c.pass = email, password
	if c.http == nil {
		c.http = &http.Client{Timeout: 30 * time.Second}
	}
	b, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+"/api/v1/auth/login", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode >= 300 {
		return fmt.Errorf("login %s: status %d body=%s", email, res.StatusCode, truncate(string(raw), 200))
	}
	var out struct {
		AccessToken string `json:"accessToken"`
		Token       string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("login decode: %w", err)
	}
	c.token = out.AccessToken
	if c.token == "" {
		c.token = out.Token
	}
	if c.token == "" {
		return fmt.Errorf("login %s: empty access token", email)
	}
	c.Log.Info("login ok", "actor", c.Actor, "email", email)
	return nil
}

// JSON performs an authenticated JSON request and decodes into dest when non-nil.
func (c *Client) JSON(ctx context.Context, method, path string, body any, dest any) (int, error) {
	return c.doJSON(ctx, method, path, body, dest, true)
}

// MustJSON logs and returns error if status is not 2xx.
func (c *Client) MustJSON(ctx context.Context, method, path string, body any, dest any) error {
	status, err := c.JSON(ctx, method, path, body, dest)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("%s %s → %d", method, path, status)
	}
	return nil
}

// LogJSON logs status for every call (success or expected failure).
func (c *Client) LogJSON(ctx context.Context, action, method, path string, body any, dest any) (int, error) {
	status, err := c.JSON(ctx, method, path, body, dest)
	if err != nil {
		c.Log.Error("http", "actor", c.Actor, "action", action, "method", method, "path", path, "err", err)
		return status, err
	}
	level := "info"
	if status >= 400 {
		level = "warn"
	}
	if level == "warn" {
		c.Log.Warn("http", "actor", c.Actor, "action", action, "method", method, "path", path, "status", status)
	} else {
		c.Log.Info("http", "actor", c.Actor, "action", action, "method", method, "path", path, "status", status)
	}
	return status, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, dest any, auth bool) (int, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.Base, "/")+path, rdr)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if dest != nil && len(raw) > 0 && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, dest); err != nil {
			return res.StatusCode, fmt.Errorf("decode: %w body=%s", err, truncate(string(raw), 200))
		}
	}
	if res.StatusCode >= 300 && dest == nil {
		c.Log.Debug("http body", "status", res.StatusCode, "body", truncate(string(raw), 300))
	}
	return res.StatusCode, nil
}

// MultipartPOD uploads a minimal POD photo+signature.
func (c *Client) MultipartPOD(ctx context.Context, jobID, stopID, signedBy string, lat, lng float64) (int, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("signedBy", signedBy)
	_ = w.WriteField("notes", "simday POD")
	_ = w.WriteField("lat", fmt.Sprintf("%.6f", lat))
	_ = w.WriteField("lng", fmt.Sprintf("%.6f", lng))
	png := tinyPNG()
	pw, _ := w.CreateFormFile("photo", "pod.png")
	_, _ = pw.Write(png)
	sw, _ := w.CreateFormFile("signature", "sig.png")
	_, _ = sw.Write(png)
	_ = w.Close()

	path := fmt.Sprintf("/api/v1/jobs/%s/stops/%s/pod", jobID, stopID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+path, &buf)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Idempotency-Key", fmt.Sprintf("simday-pod-%s-%d", stopID, time.Now().UnixNano()))
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	c.Log.Info("http", "actor", c.Actor, "action", "pod", "path", path, "status", res.StatusCode, "body", truncate(string(raw), 120))
	return res.StatusCode, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// 1x1 PNG
func tinyPNG() []byte {
	return []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41, 0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x00, 0x03, 0x00, 0x01, 0x00, 0x05, 0xfe, 0xd4, 0xef, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
		0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
}

// Sleep is context-aware sleep.
func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
