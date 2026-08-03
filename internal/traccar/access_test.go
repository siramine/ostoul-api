package traccar_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/traccar"
)

func TestResolveAPIToken_UsesExistingToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/devices" {
			if r.Header.Get("Authorization") != "Bearer good-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`[]`))
			return
		}
		t.Fatalf("unexpected path %s", r.URL.Path)
	}))
	defer srv.Close()

	got, err := traccar.ResolveAPIToken(context.Background(), srv.URL, "good-token", "", "", "production")
	if err != nil {
		t.Fatal(err)
	}
	if got != "good-token" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveAPIToken_BootstrapsNewServer(t *testing.T) {
	newServer := true
	var created map[string]any
	loginAttempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/devices" && r.Method == http.MethodGet:
			auth := r.Header.Get("Authorization")
			if auth == "Bearer minted-token" {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api/server":
			_ = json.NewEncoder(w).Encode(map[string]any{"newServer": newServer})
		case r.URL.Path == "/api/users" && r.Method == http.MethodPost:
			_ = json.NewDecoder(r.Body).Decode(&created)
			if _, ok := created["administrator"]; ok {
				t.Fatal("must not send administrator on first-user create")
			}
			newServer = false
			_, _ = w.Write([]byte(`{"id":1,"administrator":true}`))
		case r.URL.Path == "/api/session" && r.Method == http.MethodPost:
			loginAttempts++
			_ = r.ParseForm()
			if r.Form.Get("email") != "admin@localhost" || r.Form.Get("password") != "admin" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			// First login fails until admin exists; second succeeds.
			if created == nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "abc"})
			_, _ = w.Write([]byte(`{"id":1}`))
		case r.URL.Path == "/api/session/token" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`"minted-token"`))
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	got, err := traccar.ResolveAPIToken(context.Background(), srv.URL, "stale", "", "", "development")
	if err != nil {
		t.Fatal(err)
	}
	if got != "minted-token" {
		t.Fatalf("got %q", got)
	}
	if created["email"] != "admin@localhost" {
		t.Fatalf("created %+v", created)
	}
	if loginAttempts < 2 {
		t.Fatalf("expected login before and after create, got %d", loginAttempts)
	}
}

func TestResolveAPIToken_MintsWhenTokenStale(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/devices":
			if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer fresh") {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api/server":
			_ = json.NewEncoder(w).Encode(map[string]any{"newServer": false})
		case r.URL.Path == "/api/session":
			_ = r.ParseForm()
			if r.Form.Get("email") != "ops@example.com" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "xyz"})
			_, _ = w.Write([]byte(`{"id":1}`))
		case r.URL.Path == "/api/session/token":
			_, _ = w.Write([]byte(`fresh-token`))
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	got, err := traccar.ResolveAPIToken(context.Background(), srv.URL, "stale", "ops@example.com", "secret", "production")
	if err != nil {
		t.Fatal(err)
	}
	if got != "fresh-token" {
		t.Fatalf("got %q", got)
	}
}
