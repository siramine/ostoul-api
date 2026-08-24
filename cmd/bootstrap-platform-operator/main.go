package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
)

func main() {
	fs := flag.NewFlagSet("bootstrap-platform-operator", flag.ExitOnError)
	operatorID := fs.String("operator-id", envOr("OSTOUL_PLATFORM_BOOTSTRAP_OPERATOR_ID", ""), "operator id (generated when empty)")
	email := fs.String("email", envOr("OSTOUL_PLATFORM_BOOTSTRAP_EMAIL", ""), "operator email")
	name := fs.String("name", envOr("OSTOUL_PLATFORM_BOOTSTRAP_NAME", ""), "operator display name")
	password := fs.String("password", envOr("OSTOUL_PLATFORM_BOOTSTRAP_PASSWORD", ""), "operator password (≥12 chars; not \"password\" in production)")
	role := fs.String("role", envOr("OSTOUL_PLATFORM_BOOTSTRAP_ROLE", platformcontrol.RoleOwner), "PlatformOwner|PlatformBilling|PlatformSupport|PlatformOps")
	_ = fs.Parse(os.Args[1:])

	if strings.TrimSpace(*email) == "" || strings.TrimSpace(*password) == "" || strings.TrimSpace(*name) == "" {
		fmt.Fprintln(os.Stderr, `ostoul-bootstrap-platform-operator — create platform operator (no public signup)

Usage:
  go run ./cmd/bootstrap-platform-operator -email ops@ostoul.com -name "Ops Lead" -password '…'
  go run ./cmd/bootstrap-platform-operator -email billing@ostoul.com -name "Billing" -role PlatformBilling -password '…'

Env overrides: OSTOUL_PLATFORM_BOOTSTRAP_OPERATOR_ID, OSTOUL_PLATFORM_BOOTSTRAP_EMAIL,
  OSTOUL_PLATFORM_BOOTSTRAP_NAME, OSTOUL_PLATFORM_BOOTSTRAP_PASSWORD, OSTOUL_PLATFORM_BOOTSTRAP_ROLE

Production: make migrate && go run ./cmd/bootstrap-platform-operator …
Additional operators: Phase 6 API / Control Operators UI (CLI remains for emergencies)`)
		os.Exit(2)
	}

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

	var roles []string
	if strings.TrimSpace(*role) != "" {
		roles = []string{*role}
	}
	res, err := platformcontrol.CreateOperator(ctx, pool, platformcontrol.BootstrapOptions{
		OperatorID: *operatorID,
		Email:      *email,
		Name:       *name,
		Password:   *password,
		Roles:      roles,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Println("platform operator bootstrap complete:")
	fmt.Printf("  operator: %s\n", res.OperatorID)
	fmt.Printf("  email:    %s\n", res.Email)
	fmt.Printf("  name:     %s\n", res.Name)
	fmt.Printf("  roles:    %s\n", strings.Join(res.Roles, ", "))
	fmt.Println("  store the password in a password manager; enroll MFA on first login (Phase 1)")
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
