//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"

	"github.com/ostoul/ostoul-api/internal/bootstrap"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func TestMigratePurgesSeedLogins(t *testing.T) {
	url := os.Getenv("OSTOUL_DATABASE_URL")
	if url == "" {
		t.Skip("OSTOUL_DATABASE_URL not set")
	}
	ctx := context.Background()
	dir := os.Getenv("OSTOUL_MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}
	if err := migrate.Up(url, dir); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// Fresh migrate (or re-purge) must leave zero known seed login IDs.
	if err := bootstrap.PurgeDevSeedLogins(ctx, pool); err != nil {
		t.Fatal(err)
	}
	n, err := bootstrap.CountSeedLogins(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("expected 0 seed logins after purge, got %d", n)
	}

	// Bootstrap creates a real Admin that can exist without seed IDs.
	email := "bootstrap-" + ids.New("t") + "@example.com"
	res, err := bootstrap.CreateTenantAdmin(ctx, pool, bootstrap.Options{
		TenantName: "Bootstrap Pilot",
		Email:      email,
		Name:       "Bootstrap Admin",
		Password:   "bootstrap-secret-ok",
		Plan:       "enterprise",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.UserID == "" || res.TenantID == "" {
		t.Fatalf("empty result %+v", res)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM org_users WHERE user_id=$1`, res.UserID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenant_memberships WHERE user_id=$1`, res.UserID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, res.UserID)
		_, _ = pool.Exec(ctx, `DELETE FROM subscriptions WHERE tenant_id=$1`, res.TenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, res.TenantID)
	})

	n, err = bootstrap.CountSeedLogins(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("bootstrap must not recreate seed ids, got %d", n)
	}
}
