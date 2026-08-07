package v1_test

import (
	"testing"

	v1 "github.com/ostoul/ostoul-api/internal/transport/http/v1"
)

func TestWSOriginAllowed(t *testing.T) {
	cases := []struct {
		name   string
		deps   v1.Dependencies
		origin string
		want   bool
	}{
		{
			name:   "allowlisted",
			deps:   v1.Dependencies{WSAllowedOrigins: []string{"http://localhost:5173"}},
			origin: "http://localhost:5173",
			want:   true,
		},
		{
			name:   "denied",
			deps:   v1.Dependencies{WSAllowedOrigins: []string{"http://localhost:5173"}},
			origin: "https://evil.example",
			want:   false,
		},
		{
			name:   "empty origin with allowlist",
			deps:   v1.Dependencies{WSAllowedOrigins: []string{"http://localhost:5173"}},
			origin: "",
			want:   false,
		},
		{
			name:   "empty allowlist permits pre-check",
			deps:   v1.Dependencies{Env: "development"},
			origin: "http://anywhere.example",
			want:   true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := v1.WSOriginAllowedForTest(tc.deps, tc.origin)
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
