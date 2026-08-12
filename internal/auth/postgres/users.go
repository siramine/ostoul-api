package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type UserRepo struct{ Pool *pgxpool.Pool }

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (auth.UserRecord, error) {
	var u auth.UserRecord
	var verifiedAt *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, email, name, password_hash, status, COALESCE(driver_id,''), email_verified_at
		FROM users WHERE email=$1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Status, &u.DriverID, &verifiedAt)
	if err != nil {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	u.EmailVerified = verifiedAt != nil
	return u, nil
}

func (r *UserRepo) FindByID(ctx context.Context, userID string) (auth.UserRecord, error) {
	var u auth.UserRecord
	var verifiedAt *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, email, name, password_hash, status, COALESCE(driver_id,''), email_verified_at
		FROM users WHERE id=$1`, userID).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Status, &u.DriverID, &verifiedAt)
	if err != nil {
		return auth.UserRecord{}, apperr.NotFound("user")
	}
	u.EmailVerified = verifiedAt != nil
	return u, nil
}

func (r *UserRepo) UpdatePasswordHash(ctx context.Context, userID, passwordHash string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE users SET password_hash=$2 WHERE id=$1`, userID, passwordHash)
	if err != nil {
		return apperr.Internal("update password", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("user")
	}
	return nil
}

func (r *UserRepo) MarkEmailVerified(ctx context.Context, userID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE users SET email_verified_at=COALESCE(email_verified_at, now()) WHERE id=$1`, userID)
	if err != nil {
		return apperr.Internal("mark email verified", err)
	}
	return nil
}

func (r *UserRepo) ActivateInvitedUser(ctx context.Context, userID, name string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if name != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET name=$2, status='active', email_verified_at=COALESCE(email_verified_at, now())
			WHERE id=$1`, userID, name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE org_users SET name=$2, status='active' WHERE user_id=$1`, userID, name); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET status='active', email_verified_at=COALESCE(email_verified_at, now())
			WHERE id=$1`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE org_users SET status='active' WHERE user_id=$1`, userID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) HasMembership(ctx context.Context, userID, tenantID string) (string, bool, error) {
	var role string
	err := r.Pool.QueryRow(ctx, `
		SELECT role FROM tenant_memberships WHERE user_id=$1 AND tenant_id=$2`, userID, tenantID).
		Scan(&role)
	if err != nil {
		return "", false, nil
	}
	return role, true, nil
}

func (r *UserRepo) PrimaryMembership(ctx context.Context, userID string) (string, string, error) {
	var tenantID, role string
	err := r.Pool.QueryRow(ctx, `
		SELECT tenant_id, role FROM tenant_memberships WHERE user_id=$1 ORDER BY tenant_id LIMIT 1`, userID).
		Scan(&tenantID, &role)
	if err != nil {
		return "", "", err
	}
	return tenantID, role, nil
}

func (r *UserRepo) ListOrgs(ctx context.Context, userID string) ([]auth.Org, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT t.id, t.name, COALESCE(t.plan, ''), m.role,
			COALESCE(t.currency, 'MAD'),
			COALESCE(t.report_header, ''), COALESCE(t.report_footer, ''),
			COALESCE(t.logo_storage_key, ''),
			COALESCE(t.mfa_required, false)
		FROM tenant_memberships m
		JOIN tenants t ON t.id = m.tenant_id
		WHERE m.user_id = $1
		ORDER BY t.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auth.Org
	for rows.Next() {
		var o auth.Org
		var logoKey string
		if err := rows.Scan(&o.ID, &o.Name, &o.Plan, &o.Role, &o.Currency, &o.ReportHeader, &o.ReportFooter, &logoKey, &o.MFARequired); err != nil {
			return nil, err
		}
		o.LogoKey = logoKey
		o.HasLogo = logoKey != ""
		out = append(out, o)
	}
	if out == nil {
		out = []auth.Org{}
	}
	return out, rows.Err()
}

// GetOrg loads a tenant row by id (display name + plan + branding).
func (r *UserRepo) GetOrg(ctx context.Context, tenantID string) (auth.Org, error) {
	var o auth.Org
	var logoKey string
	err := r.Pool.QueryRow(ctx, `
		SELECT id, name, COALESCE(plan, ''), COALESCE(currency, 'MAD'),
			COALESCE(report_header, ''), COALESCE(report_footer, ''),
			COALESCE(logo_storage_key, ''),
			COALESCE(mfa_required, false)
		FROM tenants WHERE id=$1`, tenantID).
		Scan(&o.ID, &o.Name, &o.Plan, &o.Currency, &o.ReportHeader, &o.ReportFooter, &logoKey, &o.MFARequired)
	if err != nil {
		if err == pgx.ErrNoRows {
			return auth.Org{}, apperr.NotFound("organization")
		}
		return auth.Org{}, err
	}
	o.LogoKey = logoKey
	o.HasLogo = logoKey != ""
	return o, nil
}

// UpdateOrg updates the organization display name and optional branding fields.
func (r *UserRepo) UpdateOrg(ctx context.Context, tenantID string, in auth.OrgUpdate) (auth.Org, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return auth.Org{}, apperr.Validation("name is required")
	}
	if len(name) > 120 {
		return auth.Org{}, apperr.Validation("name is too long")
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency != "" {
		if len(currency) != 3 {
			return auth.Org{}, apperr.Validation("currency must be a 3-letter ISO 4217 code")
		}
		for _, ch := range currency {
			if ch < 'A' || ch > 'Z' {
				return auth.Org{}, apperr.Validation("currency must be a 3-letter ISO 4217 code")
			}
		}
	}
	var err error
	var rowsAffected int64
	if in.ApplyBranding {
		header := strings.TrimSpace(in.ReportHeader)
		footer := strings.TrimSpace(in.ReportFooter)
		if len(header) > 500 {
			return auth.Org{}, apperr.Validation("reportHeader is too long")
		}
		if len(footer) > 500 {
			return auth.Org{}, apperr.Validation("reportFooter is too long")
		}
		if currency != "" {
			tag, execErr := r.Pool.Exec(ctx, `
				UPDATE tenants SET name=$2, report_header=$3, report_footer=$4, currency=$5 WHERE id=$1`,
				tenantID, name, header, footer, currency)
			err = execErr
			if err == nil {
				rowsAffected = tag.RowsAffected()
			}
		} else {
			tag, execErr := r.Pool.Exec(ctx, `
				UPDATE tenants SET name=$2, report_header=$3, report_footer=$4 WHERE id=$1`,
				tenantID, name, header, footer)
			err = execErr
			if err == nil {
				rowsAffected = tag.RowsAffected()
			}
		}
	} else if currency != "" {
		tag, execErr := r.Pool.Exec(ctx, `UPDATE tenants SET name=$2, currency=$3 WHERE id=$1`, tenantID, name, currency)
		err = execErr
		if err == nil {
			rowsAffected = tag.RowsAffected()
		}
	} else {
		tag, execErr := r.Pool.Exec(ctx, `UPDATE tenants SET name=$2 WHERE id=$1`, tenantID, name)
		err = execErr
		if err == nil {
			rowsAffected = tag.RowsAffected()
		}
	}
	if err != nil {
		return auth.Org{}, err
	}
	if rowsAffected == 0 {
		return auth.Org{}, apperr.NotFound("organization")
	}
	if in.MFARequired != nil {
		tag, execErr := r.Pool.Exec(ctx, `UPDATE tenants SET mfa_required=$2 WHERE id=$1`, tenantID, *in.MFARequired)
		if execErr != nil {
			return auth.Org{}, execErr
		}
		if tag.RowsAffected() == 0 {
			return auth.Org{}, apperr.NotFound("organization")
		}
	}
	return r.GetOrg(ctx, tenantID)
}

// SetLogoKey stores or clears the organization logo object key.
func (r *UserRepo) SetLogoKey(ctx context.Context, tenantID, key string) (auth.Org, error) {
	tag, err := r.Pool.Exec(ctx, `UPDATE tenants SET logo_storage_key=$2 WHERE id=$1`, tenantID, key)
	if err != nil {
		return auth.Org{}, err
	}
	if tag.RowsAffected() == 0 {
		return auth.Org{}, apperr.NotFound("organization")
	}
	return r.GetOrg(ctx, tenantID)
}

// ProvisionSSOUser creates users + tenant_memberships + org_users for JIT SSO.
func (r *UserRepo) ProvisionSSOUser(ctx context.Context, tenantID, email, name, role string) (auth.UserRecord, error) {
	if email == "" || tenantID == "" {
		return auth.UserRecord{}, apperr.Validation("email and tenant required")
	}
	if name == "" {
		name = email
	}
	if role == "" {
		role = "Viewer"
	}
	role = auth.NormalizeRole(role)

	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return auth.UserRecord{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existingID string
	_ = tx.QueryRow(ctx, `SELECT id FROM users WHERE email=$1`, email).Scan(&existingID)
	userID := existingID
	if userID == "" {
		userID = ids.New("usr")
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, name, password_hash, status, email_verified_at)
			VALUES ($1,$2,$3,'','active',now())`, userID, email, name); err != nil {
			return auth.UserRecord{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET name=$2, status='active', email_verified_at=COALESCE(email_verified_at, now()) WHERE id=$1`, userID, name); err != nil {
			return auth.UserRecord{}, err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_memberships (tenant_id, user_id, role)
		VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		tenantID, userID, role); err != nil {
		return auth.UserRecord{}, err
	}

	var orgID string
	_ = tx.QueryRow(ctx, `
		SELECT id FROM org_users WHERE tenant_id=$1 AND lower(email)=lower($2)`, tenantID, email).Scan(&orgID)
	if orgID == "" {
		orgID = ids.New("usr")
		if _, err := tx.Exec(ctx, `
			INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
			VALUES ($1,$2,$3,$4,$5,$6,'active',false,'')`,
			orgID, tenantID, userID, name, email, role); err != nil {
			return auth.UserRecord{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE org_users SET user_id=$3, name=$4, role=$5, status='active'
			WHERE id=$1 AND tenant_id=$2`,
			orgID, tenantID, userID, name, role); err != nil {
			return auth.UserRecord{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return auth.UserRecord{}, err
	}
	return auth.UserRecord{ID: userID, Email: email, Name: name, Status: "active", EmailVerified: true}, nil
}
