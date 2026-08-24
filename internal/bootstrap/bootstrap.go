// Package bootstrap provisions the first tenant Admin without migration seed logins.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// ErrEmailExists is returned when CreateTenantAdmin / PublicSignup finds a duplicate email.
var ErrEmailExists = errors.New("email already exists")

// Known migration seed user IDs (password was historically "password").
var SeedUserIDs = []string{"user_dispatcher", "user_viewer", "user_admin"}

// DevPasswordHash is bcrypt for the local-only password "password" (same as historic migrations).
const DevPasswordHash = "$2a$10$TLTrwUuv7FeKDHFE8mQby.CU1I12jarBrpNS2pTfrDAnHfonPZhHu"

const (
	DevTenantID       = "org_atlas"
	DevTenantName     = "Atlas Transport"
	DevDispatcherID   = "user_dispatcher"
	DevViewerID       = "user_viewer"
	DevAdminID        = "user_admin"
	DevDispatcherMail = "dispatcher@atlas-transport.ma"
	DevViewerMail     = "viewer@atlas-transport.ma"
	DevAdminMail      = "admin@atlas-transport.ma"
)

// Options for CreateTenantAdmin.
type Options struct {
	TenantID   string
	TenantName string
	Plan       string // starter | professional | enterprise (normalized)
	Email      string
	Name       string
	Password   string
	UserID     string // optional stable id; generated when empty
	// SkipEmailVerified leaves email_verified_at NULL (public signup with SMTP).
	SkipEmailVerified bool
	// RecordConsent writes Terms + Privacy acceptances in the same transaction (public signup).
	RecordConsent bool
	ClientIP      string
	UserAgent     string

	// Locale / commercial metadata (platform provision + extended bootstrap).
	DefaultLocale string // en | fr | ar
	Timezone      string // IANA; default UTC
	CountryCode   string // ISO 3166-1 alpha-2
	Currency      string // ISO 4217; default MAD

	// SubscriptionStatus is active (default) or trialing.
	SubscriptionStatus string
	// TrialEndsAt is required when SubscriptionStatus is trialing.
	TrialEndsAt *time.Time

	// InviteOnly creates an invited Admin with empty password (IssueInvite after commit).
	InviteOnly bool
}

// Current legal document versions (match ostoul-web legal page "Last updated").
const (
	LegalTermsVersion   = "2026-08-08"
	LegalPrivacyVersion = "2026-08-08"
)

// Result of a successful bootstrap.
type Result struct {
	TenantID string
	UserID   string
	Email    string
	Role     string
	Plan     string
}

// Validate checks operator input before touching the database.
func Validate(opts Options) error {
	if strings.TrimSpace(opts.TenantName) == "" && strings.TrimSpace(opts.TenantID) == "" {
		return errors.New("tenant name or tenant id is required")
	}
	if strings.TrimSpace(opts.Email) == "" {
		return errors.New("email is required")
	}
	if !strings.Contains(opts.Email, "@") {
		return errors.New("email looks invalid")
	}
	if strings.TrimSpace(opts.Name) == "" {
		return errors.New("name is required")
	}
	if !opts.InviteOnly {
		if opts.Password == "password" || strings.EqualFold(opts.Password, "password") {
			return errors.New(`password "password" is never allowed (migration seed credential)`)
		}
		if utf8.RuneCountInString(opts.Password) < 12 {
			return errors.New("password must be at least 12 characters")
		}
	} else if strings.TrimSpace(opts.Password) != "" {
		return errors.New("password must be empty when inviteOnly is true")
	}
	plan := billing.NormalizePlan(opts.Plan)
	if opts.Plan != "" && !billing.ValidPlan(plan) {
		return fmt.Errorf("invalid plan %q (starter, professional, or enterprise)", opts.Plan)
	}
	if loc := strings.TrimSpace(opts.DefaultLocale); loc != "" {
		switch strings.ToLower(loc) {
		case "en", "fr", "ar":
		default:
			return errors.New("defaultLocale must be en, fr, or ar")
		}
	}
	if tz := strings.TrimSpace(opts.Timezone); tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return errors.New("timezone must be a valid IANA timezone")
		}
	}
	if cc := strings.TrimSpace(opts.CountryCode); cc != "" {
		if len(cc) != 2 || !isAlpha(cc) {
			return errors.New("countryCode must be ISO 3166-1 alpha-2")
		}
	}
	if cur := strings.TrimSpace(opts.Currency); cur != "" {
		if len(cur) != 3 || !isAlpha(cur) {
			return errors.New("currency must be ISO 4217")
		}
	}
	status := strings.ToLower(strings.TrimSpace(opts.SubscriptionStatus))
	switch status {
	case "", "active":
		// ok
	case "trialing":
		if opts.TrialEndsAt == nil || opts.TrialEndsAt.IsZero() {
			return errors.New("trialEndsAt is required when status is trialing")
		}
		if !opts.TrialEndsAt.After(time.Now().UTC()) {
			return errors.New("trialEndsAt must be in the future")
		}
	default:
		return errors.New("subscription status must be active or trialing")
	}
	return nil
}

func isAlpha(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}

// CreateTenantAdmin inserts tenant + Admin user + membership + org_users + subscription.
// Idempotent on email: refuses if the email already exists.
func CreateTenantAdmin(ctx context.Context, pool *pgxpool.Pool, opts Options) (Result, error) {
	if err := Validate(opts); err != nil {
		return Result{}, err
	}
	plan := billing.NormalizePlan(opts.Plan)
	if plan == "" {
		plan = "enterprise"
	}
	tenantID := strings.TrimSpace(opts.TenantID)
	if tenantID == "" {
		tenantID = ids.New("org")
	}
	tenantName := strings.TrimSpace(opts.TenantName)
	if tenantName == "" {
		tenantName = tenantID
	}
	userID := strings.TrimSpace(opts.UserID)
	if userID == "" {
		userID = ids.New("usr")
	}
	email := strings.ToLower(strings.TrimSpace(opts.Email))
	name := strings.TrimSpace(opts.Name)

	locale := strings.ToLower(strings.TrimSpace(opts.DefaultLocale))
	if locale == "" {
		locale = "en"
	}
	tz := strings.TrimSpace(opts.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	country := strings.ToUpper(strings.TrimSpace(opts.CountryCode))
	currency := strings.ToUpper(strings.TrimSpace(opts.Currency))
	if currency == "" {
		currency = "MAD"
	}
	subStatus := strings.ToLower(strings.TrimSpace(opts.SubscriptionStatus))
	if subStatus == "" {
		subStatus = "active"
	}
	var trialEnds *time.Time
	if subStatus == "trialing" && opts.TrialEndsAt != nil {
		t := opts.TrialEndsAt.UTC()
		trialEnds = &t
	}

	hash := ""
	if !opts.InviteOnly {
		var err error
		hash, err = auth.HashPassword(opts.Password)
		if err != nil {
			return Result{}, fmt.Errorf("hash password: %w", err)
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing string
	_ = tx.QueryRow(ctx, `SELECT id FROM users WHERE lower(email)=lower($1)`, email).Scan(&existing)
	if existing != "" {
		return Result{}, fmt.Errorf("%w: %s", ErrEmailExists, email)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO tenants (id, name, plan, country_code, timezone, default_locale, currency)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			plan = EXCLUDED.plan,
			country_code = EXCLUDED.country_code,
			timezone = EXCLUDED.timezone,
			default_locale = EXCLUDED.default_locale,
			currency = EXCLUDED.currency`,
		tenantID, tenantName, plan, country, tz, locale, currency); err != nil {
		return Result{}, fmt.Errorf("tenant: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO subscriptions (tenant_id, plan, status, trial_ends_at, updated_at)
		VALUES ($1,$2,$3,$4,now())
		ON CONFLICT (tenant_id) DO UPDATE SET
			plan = EXCLUDED.plan,
			status = EXCLUDED.status,
			trial_ends_at = EXCLUDED.trial_ends_at,
			updated_at = now()`,
		tenantID, plan, subStatus, trialEnds); err != nil {
		return Result{}, fmt.Errorf("subscription: %w", err)
	}

	userStatus := "active"
	orgStatus := "active"
	if opts.InviteOnly {
		userStatus = "invited"
		orgStatus = "invited"
	}

	if opts.InviteOnly || opts.SkipEmailVerified {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, name, password_hash, status)
			VALUES ($1,$2,$3,$4,$5)`,
			userID, email, name, hash, userStatus); err != nil {
			return Result{}, fmt.Errorf("user: %w", err)
		}
	} else {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, name, password_hash, status, email_verified_at)
			VALUES ($1,$2,$3,$4,'active',now())`,
			userID, email, name, hash); err != nil {
			return Result{}, fmt.Errorf("user: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_memberships (tenant_id, user_id, role)
		VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		tenantID, userID, auth.RoleAdmin); err != nil {
		return Result{}, fmt.Errorf("membership: %w", err)
	}

	orgID := userID
	if _, err := tx.Exec(ctx, `
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,false,'')
		ON CONFLICT (id) DO UPDATE SET
			user_id = EXCLUDED.user_id, name = EXCLUDED.name, email = EXCLUDED.email,
			role = EXCLUDED.role, status = EXCLUDED.status`,
		orgID, tenantID, userID, name, email, auth.RoleAdmin, orgStatus); err != nil {
		return Result{}, fmt.Errorf("org_users: %w", err)
	}

	if opts.RecordConsent {
		if err := insertConsentAcceptances(ctx, tx, tenantID, userID, opts.ClientIP, opts.UserAgent); err != nil {
			return Result{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return Result{
		TenantID: tenantID,
		UserID:   userID,
		Email:    email,
		Role:     auth.RoleAdmin,
		Plan:     plan,
	}, nil
}

func insertConsentAcceptances(ctx context.Context, tx pgx.Tx, tenantID, userID, ip, userAgent string) error {
	docs := []struct {
		document string
		version  string
	}{
		{"terms", LegalTermsVersion},
		{"privacy", LegalPrivacyVersion},
	}
	for _, d := range docs {
		id := ids.New("consent")
		if _, err := tx.Exec(ctx, `
			INSERT INTO consent_acceptances (id, tenant_id, user_id, document, version, ip, user_agent)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			id, tenantID, userID, d.document, d.version, strings.TrimSpace(ip), strings.TrimSpace(userAgent)); err != nil {
			return fmt.Errorf("consent %s: %w", d.document, err)
		}
	}
	return nil
}

// PublicSignup provisions a self-serve SaaS tenant Admin on the starter plan.
// Ops bootstrap (CreateTenantAdmin) may still choose enterprise or a custom plan.
func PublicSignup(ctx context.Context, pool *pgxpool.Pool, opts Options) (Result, error) {
	if strings.TrimSpace(opts.Plan) == "" {
		opts.Plan = "starter"
	}
	return CreateTenantAdmin(ctx, pool, opts)
}

// EnsureDevSeedLogins recreates atlas demo auth users (password "password") for local/dev.
// Safe to call from cmd/seed after migration 000040 purged them. Not for production.
func EnsureDevSeedLogins(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO tenants (id, name, plan) VALUES ($1,$2,'enterprise')
		ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, plan='enterprise'`, DevTenantID, DevTenantName); err != nil {
		return fmt.Errorf("tenant: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO subscriptions (tenant_id, plan, status, updated_at)
		VALUES ($1,'enterprise','active',now())
		ON CONFLICT (tenant_id) DO UPDATE SET plan='enterprise', status='active', updated_at=now()`, DevTenantID); err != nil {
		return fmt.Errorf("subscription: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO alert_rules (id, tenant_id, name, rule_type, threshold, active) VALUES
		('rule_overspeed',$1,'Default overspeed','overspeed',120,false)
		ON CONFLICT (id) DO NOTHING`, DevTenantID); err != nil {
		return fmt.Errorf("alert_rules: %w", err)
	}

	type row struct {
		id, email, name, role string
	}
	users := []row{
		{DevDispatcherID, DevDispatcherMail, "Amine Kaabouch", auth.RoleDispatcher},
		{DevViewerID, DevViewerMail, "Younes Benali", auth.RoleViewer},
		{DevAdminID, DevAdminMail, "Noura Alaoui", auth.RoleAdmin},
	}
	for _, u := range users {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, name, password_hash, status, email_verified_at)
			VALUES ($1,$2,$3,$4,'active',now())
			ON CONFLICT (id) DO UPDATE SET
				email=EXCLUDED.email, name=EXCLUDED.name,
				password_hash=EXCLUDED.password_hash, status='active',
				email_verified_at=COALESCE(users.email_verified_at, now())`,
			u.id, u.email, u.name, DevPasswordHash); err != nil {
			return fmt.Errorf("user %s: %w", u.id, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tenant_memberships (tenant_id, user_id, role)
			VALUES ($1,$2,$3)
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
			DevTenantID, u.id, u.role); err != nil {
			return fmt.Errorf("membership %s: %w", u.id, err)
		}
		mfa := u.role == auth.RoleAdmin || u.role == auth.RoleDispatcher
		if _, err := tx.Exec(ctx, `
			INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
			VALUES ($1,$2,$3,$4,$5,$6,'active',$7,'now')
			ON CONFLICT (id) DO UPDATE SET
				user_id=EXCLUDED.user_id, name=EXCLUDED.name, email=EXCLUDED.email,
				role=EXCLUDED.role, status=EXCLUDED.status, mfa=EXCLUDED.mfa`,
			u.id, DevTenantID, u.id, u.name, u.email, u.role, mfa); err != nil {
			return fmt.Errorf("org_users %s: %w", u.id, err)
		}
	}
	return nil
}

// PurgeDevSeedLogins applies the same deletes as migration 000040 / scripts/purge-dev-seed.sql.
func PurgeDevSeedLogins(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	stmts := []string{
		`DELETE FROM job_events WHERE id LIKE 'jevt_demo_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM job_pods WHERE id LIKE 'jpod_demo_%' OR job_id LIKE 'job_demo_%' OR stop_id LIKE 'jstop_demo_%'`,
		`DELETE FROM job_stops WHERE id LIKE 'jstop_demo_%' OR job_id LIKE 'job_demo_%'`,
		`DELETE FROM jobs WHERE id LIKE 'job_demo_%'`,
		`DELETE FROM dvir_templates WHERE id = 'dvir_tpl_demo'`,
		`DELETE FROM org_users WHERE id IN ('user_dispatcher', 'user_viewer', 'user_admin')
		   OR user_id IN ('user_dispatcher', 'user_viewer', 'user_admin')`,
		`DELETE FROM tenant_memberships WHERE user_id IN ('user_dispatcher', 'user_viewer', 'user_admin')`,
		`DELETE FROM users WHERE id IN ('user_dispatcher', 'user_viewer', 'user_admin')`,
		`DELETE FROM tenant_memberships WHERE tenant_id = 'org_demo'`,
		`DELETE FROM subscriptions WHERE tenant_id = 'org_demo'`,
		`DELETE FROM onboarding_states WHERE tenant_id = 'org_demo'`,
		`DELETE FROM tenants WHERE id = 'org_demo'`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return tx.Commit(ctx)
}

// CountSeedLogins returns how many known seed user IDs still exist (for smoke checks).
func CountSeedLogins(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var n int
	err := pool.QueryRow(ctx, `
		SELECT count(*) FROM users
		WHERE id = ANY($1)`, SeedUserIDs).Scan(&n)
	return n, err
}
