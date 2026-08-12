package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/config"
)

func TestLoadReadsDotEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "OSTOUL_DATABASE_URL=postgres://test:test@localhost:5432/ostoul?sslmode=disable\nOSTOUL_STORE=postgres\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	os.Unsetenv("OSTOUL_DATABASE_URL")
	os.Unsetenv("OSTOUL_STORE")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL == "" {
		t.Fatal("expected DATABASE_URL from .env")
	}
}

func TestLoadTraccarWebhookSecretGuard(t *testing.T) {
	// Isolate from any repo .env and leftover process env.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	base := map[string]string{
		"OSTOUL_STORE":          "memory",
		"OSTOUL_DATABASE_URL":   "",
		"OSTOUL_JWT_SECRET":     "unit-test-jwt-secret-at-least-32b",
		"OSTOUL_AUTO_MIGRATE":   "false",
		"OSTOUL_WEB_BASE_URL":   "https://fleet.example.com",
	}

	cases := []struct {
		name       string
		env        map[string]string
		wantErr    string
		wantJWTTTL time.Duration
	}{
		{
			name: "development allows dev-webhook-secret",
			env: map[string]string{
				"OSTOUL_ENV":                     "development",
				"OSTOUL_TRACCAR_ENABLED":         "true",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET":  "dev-webhook-secret",
				"OSTOUL_WS_ALLOWED_ORIGINS":      "",
			},
		},
		{
			name: "development allows empty secret at load",
			env: map[string]string{
				"OSTOUL_ENV":                    "development",
				"OSTOUL_TRACCAR_ENABLED":        "true",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET": "",
			},
		},
		{
			name: "production rejects empty secret when Traccar enabled",
			env: map[string]string{
				"OSTOUL_ENV":                    "production",
				"OSTOUL_TRACCAR_ENABLED":        "true",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET": "",
				"OSTOUL_WS_ALLOWED_ORIGINS":     "https://fleet.example.com",
			},
			wantErr: "OSTOUL_TRACCAR_WEBHOOK_SECRET",
		},
		{
			name: "production rejects dev-webhook-secret",
			env: map[string]string{
				"OSTOUL_ENV":                    "production",
				"OSTOUL_TRACCAR_ENABLED":        "true",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET": "dev-webhook-secret",
				"OSTOUL_WS_ALLOWED_ORIGINS":     "https://fleet.example.com",
			},
			wantErr: "OSTOUL_TRACCAR_WEBHOOK_SECRET",
		},
		{
			name: "staging rejects empty secret when Traccar enabled",
			env: map[string]string{
				"OSTOUL_ENV":                    "staging",
				"OSTOUL_TRACCAR_ENABLED":        "true",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET": "",
			},
			wantErr: "OSTOUL_TRACCAR_WEBHOOK_SECRET",
		},
		{
			name: "staging rejects dev-webhook-secret",
			env: map[string]string{
				"OSTOUL_ENV":                    "staging",
				"OSTOUL_TRACCAR_ENABLED":        "true",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET": "dev-webhook-secret",
			},
			wantErr: "OSTOUL_TRACCAR_WEBHOOK_SECRET",
		},
		{
			name: "staging accepts strong secret",
			env: map[string]string{
				"OSTOUL_ENV":                    "staging",
				"OSTOUL_TRACCAR_ENABLED":        "true",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET": "staging-webhook-secret-value",
				"OSTOUL_WS_ALLOWED_ORIGINS":     "https://staging.example.com",
			},
		},
		{
			name: "production with Traccar disabled skips webhook secret guard",
			env: map[string]string{
				"OSTOUL_ENV":                    "production",
				"OSTOUL_TRACCAR_ENABLED":        "false",
				"OSTOUL_TRACCAR_WEBHOOK_SECRET": "",
				"OSTOUL_WS_ALLOWED_ORIGINS":     "https://fleet.example.com",
			},
		},
		{
			name: "production requires WS origins",
			env: map[string]string{
				"OSTOUL_ENV":                "production",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "",
			},
			wantErr: "OSTOUL_WS_ALLOWED_ORIGINS",
		},
		{
			name: "production rejects short JWT secret",
			env: map[string]string{
				"OSTOUL_ENV":                "production",
				"OSTOUL_JWT_SECRET":         "too-short",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "https://fleet.example.com",
			},
			wantErr: "OSTOUL_JWT_SECRET must be at least 32",
		},
		{
			name: "production rejects sslmode=disable without break-glass",
			env: map[string]string{
				"OSTOUL_ENV":                "production",
				"OSTOUL_STORE":              "postgres",
				"OSTOUL_DATABASE_URL":       "postgres://ostoul:x@postgres:5432/ostoul?sslmode=disable",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "https://fleet.example.com",
			},
			wantErr: "sslmode=disable",
		},
		{
			name: "production allows sslmode=disable with break-glass",
			env: map[string]string{
				"OSTOUL_ENV":                "production",
				"OSTOUL_STORE":              "postgres",
				"OSTOUL_DATABASE_URL":       "postgres://ostoul:x@postgres:5432/ostoul?sslmode=disable",
				"OSTOUL_ALLOW_INSECURE_DB":  "true",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "https://fleet.example.com",
			},
		},
		{
			name: "production rejects AUTO_MIGRATE=true without break-glass",
			env: map[string]string{
				"OSTOUL_ENV":                "production",
				"OSTOUL_AUTO_MIGRATE":       "true",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "https://fleet.example.com",
			},
			wantErr: "OSTOUL_AUTO_MIGRATE",
		},
		{
			name: "production rejects Stripe localhost URLs when configured",
			env: map[string]string{
				"OSTOUL_ENV":                       "production",
				"OSTOUL_TRACCAR_ENABLED":           "false",
				"OSTOUL_WS_ALLOWED_ORIGINS":        "https://fleet.example.com",
				"OSTOUL_STRIPE_SECRET_KEY":         "sk_test_unit",
				"OSTOUL_STRIPE_SUCCESS_URL":        "http://localhost:5173/billing?checkout=success",
				"OSTOUL_STRIPE_CANCEL_URL":         "https://fleet.example.com/billing?checkout=cancel",
				"OSTOUL_STRIPE_PORTAL_RETURN_URL":  "https://fleet.example.com/billing",
			},
			wantErr: "OSTOUL_STRIPE_SUCCESS_URL",
		},
		{
			name: "production accepts public Stripe URLs",
			env: map[string]string{
				"OSTOUL_ENV":                       "production",
				"OSTOUL_TRACCAR_ENABLED":           "false",
				"OSTOUL_WS_ALLOWED_ORIGINS":        "https://fleet.example.com",
				"OSTOUL_STRIPE_SECRET_KEY":         "sk_test_unit",
				"OSTOUL_STRIPE_SUCCESS_URL":        "https://fleet.example.com/billing?checkout=success",
				"OSTOUL_STRIPE_CANCEL_URL":         "https://fleet.example.com/billing?checkout=cancel",
				"OSTOUL_STRIPE_PORTAL_RETURN_URL":  "https://fleet.example.com/billing",
			},
		},
		{
			name: "development defaults WS origins",
			env: map[string]string{
				"OSTOUL_ENV":                "development",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "",
			},
		},
		{
			name: "development defaults JWT TTL to 24h",
			env: map[string]string{
				"OSTOUL_ENV":             "development",
				"OSTOUL_TRACCAR_ENABLED": "false",
			},
			wantJWTTTL: 24 * time.Hour,
		},
		{
			name: "production defaults JWT TTL to 1h",
			env: map[string]string{
				"OSTOUL_ENV":                "production",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "https://fleet.example.com",
			},
			wantJWTTTL: time.Hour,
		},
		{
			name: "staging defaults JWT TTL to 1h",
			env: map[string]string{
				"OSTOUL_ENV":             "staging",
				"OSTOUL_TRACCAR_ENABLED": "false",
			},
			wantJWTTTL: time.Hour,
		},
		{
			name: "OSTOUL_JWT_TTL overrides default",
			env: map[string]string{
				"OSTOUL_ENV":                "production",
				"OSTOUL_TRACCAR_ENABLED":    "false",
				"OSTOUL_WS_ALLOWED_ORIGINS": "https://fleet.example.com",
				"OSTOUL_JWT_TTL":            "2h",
			},
			wantJWTTTL: 2 * time.Hour,
		},
		{
			name: "development OSTOUL_JWT_TTL override",
			env: map[string]string{
				"OSTOUL_ENV":             "development",
				"OSTOUL_TRACCAR_ENABLED": "false",
				"OSTOUL_JWT_TTL":         "15m",
			},
			wantJWTTTL: 15 * time.Minute,
		},
	}

	keys := []string{
		"OSTOUL_ENV",
		"OSTOUL_STORE",
		"OSTOUL_DATABASE_URL",
		"OSTOUL_JWT_SECRET",
		"OSTOUL_JWT_TTL",
		"OSTOUL_AUTO_MIGRATE",
		"OSTOUL_ALLOW_INSECURE_DB",
		"OSTOUL_ALLOW_AUTO_MIGRATE",
		"OSTOUL_ALLOW_QUERY_ACCESS_TOKEN",
		"OSTOUL_TRACCAR_ENABLED",
		"OSTOUL_TRACCAR_WEBHOOK_SECRET",
		"OSTOUL_WS_ALLOWED_ORIGINS",
		"OSTOUL_CORS_ALLOWED_ORIGINS",
		"OSTOUL_AUTH_LOGIN_RATE_PER_MIN",
		"OSTOUL_STRIPE_SECRET_KEY",
		"OSTOUL_STRIPE_SUCCESS_URL",
		"OSTOUL_STRIPE_CANCEL_URL",
		"OSTOUL_STRIPE_PORTAL_RETURN_URL",
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range keys {
				os.Unsetenv(k)
			}
			for k, v := range base {
				t.Setenv(k, v)
			}
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			cfg, err := config.Load()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tc.name == "development defaults WS origins" {
					if len(cfg.WSAllowedOrigins) == 0 {
						t.Fatal("expected development WS origin defaults")
					}
					if len(cfg.CORSAllowedOrigins) == 0 {
						t.Fatal("expected CORS to inherit WS origins")
					}
				}
				if tc.wantJWTTTL > 0 && cfg.JWTTTL != tc.wantJWTTTL {
					t.Fatalf("JWTTTL=%v want %v", cfg.JWTTTL, tc.wantJWTTTL)
				}
				return
			}
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
			}
		})
	}
}
