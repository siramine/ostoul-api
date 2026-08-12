package config_test

import (
	"os"
	"testing"

	"github.com/ostoul/ostoul-api/internal/platform/config"
)

func TestAllowQueryAccessTokenDefaults(t *testing.T) {
	keys := []string{
		"OSTOUL_ENV",
		"OSTOUL_ALLOW_QUERY_ACCESS_TOKEN",
		"OSTOUL_JWT_SECRET",
		"OSTOUL_STORE",
		"OSTOUL_DATABASE_URL",
		"OSTOUL_TRACCAR_ENABLED",
		"OSTOUL_WS_ALLOWED_ORIGINS",
	}
	for _, k := range keys {
		_ = os.Unsetenv(k)
	}
	t.Setenv("OSTOUL_STORE", "memory")
	t.Setenv("OSTOUL_TRACCAR_ENABLED", "false")

	t.Setenv("OSTOUL_ENV", "development")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AllowQueryAccessToken {
		t.Fatal("development should default AllowQueryAccessToken=true")
	}

	t.Setenv("OSTOUL_ENV", "staging")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AllowQueryAccessToken {
		t.Fatal("staging should default AllowQueryAccessToken=false")
	}

	t.Setenv("OSTOUL_ENV", "staging")
	t.Setenv("OSTOUL_ALLOW_QUERY_ACCESS_TOKEN", "true")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AllowQueryAccessToken {
		t.Fatal("explicit true should win outside production")
	}
}
