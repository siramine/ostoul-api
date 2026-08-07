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
