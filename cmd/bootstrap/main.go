package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
)

func main() {
	fs := flag.NewFlagSet("bootstrap", flag.ExitOnError)
	purge := fs.Bool("purge-dev-seed", false, "delete known migration seed logins/demo jobs (same as scripts/purge-dev-seed.sql)")
	tenantID := fs.String("tenant-id", envOr("OSTOUL_BOOTSTRAP_TENANT_ID", ""), "tenant id (generated when empty)")
	tenantName := fs.String("tenant-name", envOr("OSTOUL_BOOTSTRAP_TENANT_NAME", ""), "tenant display name")
	plan := fs.String("plan", envOr("OSTOUL_BOOTSTRAP_PLAN", "enterprise"), "starter|professional|enterprise")
	email := fs.String("email", envOr("OSTOUL_BOOTSTRAP_EMAIL", ""), "admin email")
	name := fs.String("name", envOr("OSTOUL_BOOTSTRAP_NAME", ""), "admin display name")
	password := fs.String("password", envOr("OSTOUL_BOOTSTRAP_PASSWORD", ""), "admin password (≥12 chars; not \"password\" in production)")
	_ = fs.Parse(os.Args[1:])

	cfg, err := config.Load()
	if err != nil {
		fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		fatal(err)
	}
	defer pool.Close()

	if *purge {
		if err := bootstrap.PurgeDevSeedLogins(ctx, pool); err != nil {
			fatal(err)
		}
		n, err := bootstrap.CountSeedLogins(ctx, pool)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("purged dev seed logins; remaining known seed users: %d\n", n)
		return
	}

	if strings.TrimSpace(*email) == "" || strings.TrimSpace(*password) == "" ||
		(strings.TrimSpace(*tenantName) == "" && strings.TrimSpace(*tenantID) == "") {
		fmt.Fprintln(os.Stderr, `ostoul-bootstrap — create first tenant Admin (no migration seed logins)

Usage:
  go run ./cmd/bootstrap -tenant-name "Pilot Co" -email admin@pilot.ma -name "Ada Admin" -password '…'
  go run ./cmd/bootstrap -purge-dev-seed

Env overrides: OSTOUL_BOOTSTRAP_TENANT_NAME, OSTOUL_BOOTSTRAP_TENANT_ID,
  OSTOUL_BOOTSTRAP_EMAIL, OSTOUL_BOOTSTRAP_NAME, OSTOUL_BOOTSTRAP_PASSWORD, OSTOUL_BOOTSTRAP_PLAN

Local demo users (password "password"): make seed
Production: make migrate && make bootstrap ARGS='...'`)
		os.Exit(2)
	}

	res, err := bootstrap.CreateTenantAdmin(ctx, pool, bootstrap.Options{
		TenantID:   *tenantID,
		TenantName: *tenantName,
		Plan:       *plan,
		Email:      *email,
		Name:       *name,
		Password:   *password,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Println("bootstrap complete:")
	fmt.Printf("  tenant: %s\n", res.TenantID)
	fmt.Printf("  plan:   %s\n", res.Plan)
	fmt.Printf("  admin:  %s (%s) role=%s\n", res.Email, res.UserID, res.Role)
	fmt.Println("  store the password in a password manager; rotate after first login")
	fmt.Println("  invite additional operators from the UI — do not share this password")
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
