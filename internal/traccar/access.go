package traccar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

// ResolveAPIToken returns a Traccar Bearer token that can call the REST API.
//
// Local compose often starts Traccar with newServer=true (no admin yet) or with a
// stale OSTOUL_TRACCAR_API_TOKEN after a volume reset. This helper:
//  1. probes an existing token
//  2. logs in with email/password and mints a session token
//  3. on a fresh server, creates the first admin then retries login
//
// In development, empty email/password default to admin@localhost / admin
// (the usual first-user bootstrap for local Traccar).
func ResolveAPIToken(ctx context.Context, baseURL, token, email, password, env string) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "", fmt.Errorf("traccar base URL required")
	}
	email, password = resolveCredentials(email, password, env)

	if token != "" {
		if err := probeBearer(ctx, baseURL, token); err == nil {
			return token, nil
		}
	}

	if email == "" || password == "" {
		if token != "" {
			return "", fmt.Errorf("traccar API token rejected; set OSTOUL_TRACCAR_EMAIL/PASSWORD to mint a fresh token, or update OSTOUL_TRACCAR_API_TOKEN")
		}
		return "", fmt.Errorf("traccar API credentials required (OSTOUL_TRACCAR_API_TOKEN or OSTOUL_TRACCAR_EMAIL/PASSWORD)")
	}

	minted, err := mintSessionToken(ctx, baseURL, email, password)
	if err == nil {
		return minted, nil
	}
	loginErr := err

	newServer, err := serverIsNew(ctx, baseURL)
	if err != nil {
		return "", fmt.Errorf("traccar /api/server: %w", err)
	}
	if !newServer {
		return "", fmt.Errorf("traccar login failed: %w", loginErr)
	}

	if err := createFirstAdmin(ctx, baseURL, email, password); err != nil {
		// Race / already created between login and create — try login once more.
		if minted, mintErr := mintSessionToken(ctx, baseURL, email, password); mintErr == nil {
			return minted, nil
		}
		return "", err
	}
	minted, err = mintSessionToken(ctx, baseURL, email, password)
	if err != nil {
		return "", err
	}
	return minted, nil
}

func resolveCredentials(email, password, env string) (string, string) {
	email = strings.TrimSpace(email)
	password = strings.TrimSpace(password)
	if email != "" || password != "" {
		return email, password
	}
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "development", "dev", "local", "":
		return "admin@localhost", "admin"
	default:
		return "", ""
	}
}

func probeBearer(ctx context.Context, baseURL, token string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/devices", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func serverIsNew(ctx context.Context, baseURL string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/server", nil)
	if err != nil {
		return false, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return false, err
	}
	if res.StatusCode >= 300 {
		return false, fmt.Errorf("status %d: %s", res.StatusCode, truncateErr(string(raw)))
	}
	var parsed struct {
		NewServer bool `json:"newServer"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return false, err
	}
	return parsed.NewServer, nil
}

func createFirstAdmin(ctx context.Context, baseURL, email, password string) error {
	name := email
	if i := strings.IndexByte(email, '@'); i > 0 {
		name = email[:i]
	}
	// Do not set administrator:true — on Traccar 6.x that path calls checkAdmin and
	// NPEs when there is no authenticated user. The first user is admin automatically.
	body, _ := json.Marshal(map[string]any{
		"name":     name,
		"email":    email,
		"password": password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/users", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("traccar create admin status %d: %s", res.StatusCode, truncateErr(string(raw)))
	}
	return nil
}

func mintSessionToken(ctx context.Context, baseURL, email, password string) (string, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 15 * time.Second, Jar: jar}

	form := url.Values{"email": {email}, "password": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/session", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	res.Body.Close()
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("traccar login status %d: %s", res.StatusCode, truncateErr(string(raw)))
	}

	exp := time.Now().UTC().Add(365 * 24 * time.Hour).Format("2006-01-02T15:04:05.000Z")
	tokForm := url.Values{"expiration": {exp}}
	req2, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/session/token", strings.NewReader(tokForm.Encode()))
	if err != nil {
		return "", err
	}
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res2, err := client.Do(req2)
	if err != nil {
		return "", err
	}
	raw2, _ := io.ReadAll(io.LimitReader(res2.Body, 1<<20))
	res2.Body.Close()
	if res2.StatusCode >= 300 {
		return "", fmt.Errorf("traccar mint token status %d: %s", res2.StatusCode, truncateErr(string(raw2)))
	}
	token := strings.TrimSpace(string(raw2))
	token = strings.Trim(token, `"`)
	if token == "" {
		return "", fmt.Errorf("traccar mint token returned empty body")
	}
	if err := probeBearer(ctx, baseURL, token); err != nil {
		return "", fmt.Errorf("minted traccar token failed probe: %w", err)
	}
	return token, nil
}

func truncateErr(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "(empty)"
	}
	// Prefer the exception title line over a full Java stack dump.
	if i := strings.IndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	const max = 240
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
