package httpx_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
)

func TestOriginAllowed(t *testing.T) {
	allowed := []string{"http://localhost:5173", "https://app.example.com"}
	if !httpx.OriginAllowed("http://localhost:5173", allowed) {
		t.Fatal("expected allow")
	}
	if !httpx.OriginAllowed("HTTPS://APP.EXAMPLE.COM", allowed) {
		t.Fatal("expected case-insensitive allow")
	}
	if httpx.OriginAllowed("https://evil.example", allowed) {
		t.Fatal("expected deny")
	}
	if httpx.OriginAllowed("", allowed) {
		t.Fatal("empty origin denied when allowlist set")
	}
	if httpx.OriginAllowed("http://localhost:5173", nil) {
		t.Fatal("empty allowlist denies")
	}
}

func TestOriginAllowedPortWildcard(t *testing.T) {
	allowed := []string{"http://localhost:*", "http://127.0.0.1:*"}
	if !httpx.OriginAllowed("http://localhost:8084", allowed) {
		t.Fatal("expected Expo web origin")
	}
	if !httpx.OriginAllowed("http://localhost:5173", allowed) {
		t.Fatal("expected ostoul-web origin")
	}
	if !httpx.OriginAllowed("http://127.0.0.1:8081", allowed) {
		t.Fatal("expected loopback Expo origin")
	}
	if httpx.OriginAllowed("https://localhost:8084", allowed) {
		t.Fatal("scheme must match")
	}
	if httpx.OriginAllowed("http://evil.example:8084", allowed) {
		t.Fatal("host must match")
	}
}

func TestOriginHosts(t *testing.T) {
	hosts := httpx.OriginHosts([]string{
		"http://localhost:5173",
		"https://app.example.com",
		"http://localhost:5173/",
		"bare.example:8443",
		"",
	})
	if len(hosts) != 3 {
		t.Fatalf("got %v", hosts)
	}
	if hosts[0] != "localhost:5173" || hosts[1] != "app.example.com" || hosts[2] != "bare.example:8443" {
		t.Fatalf("got %v", hosts)
	}
}
