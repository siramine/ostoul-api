package postgres_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/gdpr"
	gdprpg "github.com/ostoul/ostoul-api/internal/gdpr/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func TestEraseUser_TenantScoped(t *testing.T) {
	url := os.Getenv("OSTOUL_DATABASE_URL")
	if url == "" {
		t.Skip("OSTOUL_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	suffix := ids.New("gdprtest")
	tenantA := "tenant_a_" + suffix
	tenantB := "tenant_b_" + suffix
	userID := "user_" + suffix
	email := "gdpr-" + suffix + "@example.test"
	orgA := "ou_a_" + suffix
	orgB := "ou_b_" + suffix

	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE tenant_id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Exec(ctx, `DELETE FROM audit_entries WHERE tenant_id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Exec(ctx, `DELETE FROM org_users WHERE id IN ($1,$2)`, orgA, orgB)
		_, _ = pool.Exec(ctx, `DELETE FROM tenant_memberships WHERE user_id=$1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM jwt_user_revocations WHERE user_id=$1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	}
	cleanup()
	t.Cleanup(cleanup)

	if _, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name, plan) VALUES
		($1, 'GDPR A', 'starter'),
		($2, 'GDPR B', 'starter')`, tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, email, name, password_hash, status)
		VALUES ($1, $2, 'Shared User', 'hash', 'active')`, userID, email); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO tenant_memberships (tenant_id, user_id, role) VALUES
		($1, $3, 'Admin'),
		($2, $3, 'Viewer')`, tenantA, tenantB, userID); err != nil {
		t.Fatal(err)
	}
	// org_users.user_id is unique globally — only link tenant A; B has catalog email only.
	if _, err := pool.Exec(ctx, `
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
		VALUES ($1, $2, $3, 'Shared User', $4, 'Admin', 'active', false, '')`,
		orgA, tenantA, userID, email); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
		VALUES ($1, $2, NULL, 'Shared User', $3, 'Viewer', 'active', false, '')`,
		orgB, tenantB, email); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO notifications (id, tenant_id, user_id, channel, title, body)
		VALUES ($1, $2, $3, 'in_app', 'hello', 'world')`,
		"notif_"+suffix, tenantA, userID); err != nil {
		t.Fatal(err)
	}

	p := &gdprpg.Processor{Pool: pool}

	t.Run("foreign_tenant_cannot_erase", func(t *testing.T) {
		_, err := p.Process(ctx, gdpr.Request{
			ID: "gdpr_x_" + suffix, TenantID: "tenant_other_" + suffix,
			Type: "erase", Subject: "user:" + email,
		})
		if err == nil || !strings.Contains(err.Error(), "not found in tenant") {
			t.Fatalf("expected tenant-scoped not found, got %v", err)
		}
		var status, gotEmail string
		if err := pool.QueryRow(ctx, `SELECT status, email FROM users WHERE id=$1`, userID).Scan(&status, &gotEmail); err != nil {
			t.Fatal(err)
		}
		if status != "active" || gotEmail != email {
			t.Fatalf("login mutated by foreign tenant erase: status=%s email=%s", status, gotEmail)
		}
	})

	t.Run("erase_one_tenant_keeps_login_for_other", func(t *testing.T) {
		summary, err := p.Process(ctx, gdpr.Request{
			ID: "gdpr_a_" + suffix, TenantID: tenantA,
			Type: "erase", Subject: "user:" + email,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(summary.Summary, "login retained") {
			t.Fatalf("expected login retained summary, got %q", summary.Summary)
		}

		var status, gotEmail, name string
		if err := pool.QueryRow(ctx, `SELECT status, email, name FROM users WHERE id=$1`, userID).Scan(&status, &gotEmail, &name); err != nil {
			t.Fatal(err)
		}
		if status != "active" || gotEmail != email || name != "Shared User" {
			t.Fatalf("login should remain for tenant B: status=%s email=%s name=%s", status, gotEmail, name)
		}

		var memA int
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM tenant_memberships WHERE tenant_id=$1 AND user_id=$2`, tenantA, userID).Scan(&memA); err != nil {
			t.Fatal(err)
		}
		if memA != 0 {
			t.Fatalf("tenant A membership should be removed, got %d", memA)
		}
		var memB int
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM tenant_memberships WHERE tenant_id=$1 AND user_id=$2`, tenantB, userID).Scan(&memB); err != nil {
			t.Fatal(err)
		}
		if memB != 1 {
			t.Fatalf("tenant B membership must survive, got %d", memB)
		}

		var orgStatus string
		if err := pool.QueryRow(ctx, `SELECT status FROM org_users WHERE id=$1`, orgA).Scan(&orgStatus); err != nil {
			t.Fatal(err)
		}
		if orgStatus != "erased" {
			t.Fatalf("org_users A status=%s want erased", orgStatus)
		}
		var orgBStatus string
		if err := pool.QueryRow(ctx, `SELECT status FROM org_users WHERE id=$1`, orgB).Scan(&orgBStatus); err != nil {
			t.Fatal(err)
		}
		if orgBStatus != "active" {
			t.Fatalf("org_users B must not be erased, got %s", orgBStatus)
		}

		var notifCount int
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM notifications WHERE tenant_id=$1 AND user_id=$2`, tenantA, userID).Scan(&notifCount); err != nil {
			t.Fatal(err)
		}
		if notifCount != 0 {
			t.Fatalf("tenant A notifications should be cleared, got %d", notifCount)
		}
	})

	t.Run("erase_last_membership_wipes_login", func(t *testing.T) {
		// Link org_users B so resolveTenantUser finds the subject in B.
		if _, err := pool.Exec(ctx, `
			UPDATE org_users SET user_id=$1 WHERE id=$2`, userID, orgB); err != nil {
			t.Fatal(err)
		}
		summary, err := p.Process(ctx, gdpr.Request{
			ID: "gdpr_b_" + suffix, TenantID: tenantB,
			Type: "erase", Subject: "user:" + userID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(summary.Summary, "login wiped") {
			t.Fatalf("expected login wiped summary, got %q", summary.Summary)
		}
		var status, gotEmail string
		if err := pool.QueryRow(ctx, `SELECT status, email FROM users WHERE id=$1`, userID).Scan(&status, &gotEmail); err != nil {
			t.Fatal(err)
		}
		if status != "erased" || !strings.HasPrefix(gotEmail, "erased_") {
			t.Fatalf("login should be wiped: status=%s email=%s", status, gotEmail)
		}
		var revoked time.Time
		if err := pool.QueryRow(ctx, `
			SELECT revoked_before FROM jwt_user_revocations WHERE user_id=$1`, userID).Scan(&revoked); err != nil {
			t.Fatalf("expected jwt revocation: %v", err)
		}
	})
}
