//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func TestCreateTenantAdminExtendedFieldsAndInviteOnly(t *testing.T) {
	url := os.Getenv("OSTOUL_DATABASE_URL")
	if url == "" {
		t.Skip("OSTOUL_DATABASE_URL not set")
	}
	ctx := context.Background()
	if err := migrate.Up(url, migrationsDir(t)); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	email := "provision-" + ids.New("t") + "@example.com"
	trialEnds := time.Now().UTC().Add(14 * 24 * time.Hour)
	res, err := bootstrap.CreateTenantAdmin(ctx, pool, bootstrap.Options{
		TenantName:         "Provision Pilot",
		Plan:               "professional",
		Email:              email,
		Name:               "Invite Admin",
		InviteOnly:         true,
		DefaultLocale:      "fr",
		Timezone:           "Africa/Casablanca",
		CountryCode:        "MA",
		Currency:           "MAD",
		SubscriptionStatus: "trialing",
		TrialEndsAt:        &trialEnds,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM org_users WHERE user_id=$1`, res.UserID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenant_memberships WHERE user_id=$1`, res.UserID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, res.UserID)
		_, _ = pool.Exec(ctx, `DELETE FROM subscriptions WHERE tenant_id=$1`, res.TenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, res.TenantID)
	})

	var locale, tz, country, currency, userStatus, orgStatus, subStatus string
	var trial *time.Time
	var hash string
	err = pool.QueryRow(ctx, `
		SELECT t.default_locale, t.timezone, t.country_code, t.currency,
		       u.status, u.password_hash, o.status, s.status, s.trial_ends_at
		FROM tenants t
		JOIN users u ON u.id = $2
		JOIN org_users o ON o.user_id = u.id AND o.tenant_id = t.id
		JOIN subscriptions s ON s.tenant_id = t.id
		WHERE t.id = $1`, res.TenantID, res.UserID).Scan(
		&locale, &tz, &country, &currency, &userStatus, &hash, &orgStatus, &subStatus, &trial)
	if err != nil {
		t.Fatal(err)
	}
	if locale != "fr" || tz != "Africa/Casablanca" || country != "MA" || currency != "MAD" {
		t.Fatalf("tenant meta locale=%s tz=%s country=%s currency=%s", locale, tz, country, currency)
	}
	if userStatus != "invited" || orgStatus != "invited" || hash != "" {
		t.Fatalf("invite user status=%s org=%s hash=%q", userStatus, orgStatus, hash)
	}
	if subStatus != "trialing" || trial == nil {
		t.Fatalf("subscription status=%s trial=%v", subStatus, trial)
	}

	_, err = bootstrap.CreateTenantAdmin(ctx, pool, bootstrap.Options{
		TenantName: "Dup",
		Email:      email,
		Name:       "Other",
		InviteOnly: true,
		Plan:       "starter",
	})
	if !errors.Is(err, bootstrap.ErrEmailExists) {
		t.Fatalf("expected ErrEmailExists, got %v", err)
	}
}

func TestCreateTenantAdminRollbackOnUserConflict(t *testing.T) {
	url := os.Getenv("OSTOUL_DATABASE_URL")
	if url == "" {
		t.Skip("OSTOUL_DATABASE_URL not set")
	}
	ctx := context.Background()
	if err := migrate.Up(url, migrationsDir(t)); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	userID := ids.New("usr")
	tenantID := ids.New("org")
	emailExisting := "rollback-existing-" + ids.New("t") + "@example.com"
	emailNew := "rollback-new-" + ids.New("t") + "@example.com"

	_, err = pool.Exec(ctx, `
		INSERT INTO users (id, email, name, password_hash, status, email_verified_at)
		VALUES ($1,$2,'Existing','','active',now())`, userID, emailExisting)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM org_users WHERE tenant_id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenant_memberships WHERE tenant_id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM subscriptions WHERE tenant_id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE lower(email)=lower($1)`, emailNew)
	})

	_, err = bootstrap.CreateTenantAdmin(ctx, pool, bootstrap.Options{
		TenantID:   tenantID,
		TenantName: "Should Rollback",
		UserID:     userID, // PK conflict after tenant/subscription insert
		Email:      emailNew,
		Name:       "Admin",
		InviteOnly: true,
		Plan:       "starter",
	})
	if err == nil {
		t.Fatal("expected failure on user PK conflict")
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenants WHERE id=$1`, tenantID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("tenant should have rolled back, found %d", n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM subscriptions WHERE tenant_id=$1`, tenantID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("subscription should have rolled back, found %d", n)
	}
}
