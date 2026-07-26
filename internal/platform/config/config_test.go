package config_test

import (
	"os"
	"path/filepath"
	"testing"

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
