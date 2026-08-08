//go:build integration

package integration_test

import (
	"os"
	"path/filepath"
	"testing"
)

// migrationsDir resolves the goose migrations folder for integration tests.
// go test runs with package cwd (test/integration), so a bare "migrations"
// relative path misses the repo-root directory — walk up to go.mod instead.
func migrationsDir(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("OSTOUL_MIGRATIONS_DIR"); dir != "" {
		if filepath.IsAbs(dir) {
			return dir
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
		// Relative env path may be from repo root while cwd is the test package.
		if root := findRepoRoot(); root != "" {
			candidate := filepath.Join(root, dir)
			if st, err := os.Stat(candidate); err == nil && st.IsDir() {
				return candidate
			}
		}
		t.Fatalf("OSTOUL_MIGRATIONS_DIR=%q not found", dir)
	}
	root := findRepoRoot()
	if root == "" {
		t.Fatal("could not locate repo root (go.mod) for migrations")
	}
	dir := filepath.Join(root, "migrations")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatalf("migrations directory does not exist: %s", dir)
	}
	return dir
}

func findRepoRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
