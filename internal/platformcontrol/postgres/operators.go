package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	platformauth "github.com/ostoul/ostoul-api/internal/platformcontrol/auth"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// OperatorRepo loads and mutates platform_operators rows.
type OperatorRepo struct{ Pool *pgxpool.Pool }

func (r *OperatorRepo) FindByEmail(ctx context.Context, email string) (platformcontrol.Operator, error) {
	return r.scanOne(ctx, `
		SELECT id, email, name, password_hash, roles, status, mfa_secret, mfa_enabled,
		       password_reset_required, created_at, updated_at, last_login_at
		FROM platform_operators WHERE lower(email)=lower($1)`, email)
}

func (r *OperatorRepo) FindByID(ctx context.Context, id string) (platformcontrol.Operator, error) {
	return r.scanOne(ctx, `
		SELECT id, email, name, password_hash, roles, status, mfa_secret, mfa_enabled,
		       password_reset_required, created_at, updated_at, last_login_at
		FROM platform_operators WHERE id=$1`, id)
}

func (r *OperatorRepo) UpdateLastLogin(ctx context.Context, id string, at time.Time) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET last_login_at=$2, updated_at=now() WHERE id=$1`, id, at.UTC())
	return err
}

func (r *OperatorRepo) UpdatePasswordHash(ctx context.Context, id, passwordHash string, clearResetRequired bool) error {
	if clearResetRequired {
		_, err := r.Pool.Exec(ctx, `
			UPDATE platform_operators SET password_hash=$2, password_reset_required=false, updated_at=now()
			WHERE id=$1`, id, passwordHash)
		return err
	}
	_, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET password_hash=$2, updated_at=now() WHERE id=$1`, id, passwordHash)
	return err
}

func (r *OperatorRepo) SetPasswordResetRequired(ctx context.Context, id string, required bool) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET password_reset_required=$2, updated_at=now() WHERE id=$1`, id, required)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("platform operator")
	}
	return nil
}

func (r *OperatorRepo) ResetMFA(ctx context.Context, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET mfa_secret='', mfa_enabled=false, updated_at=now()
		WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("platform operator")
	}
	return nil
}

func (r *OperatorRepo) SetMFAPending(ctx context.Context, id, secretEncrypted string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET mfa_secret=$2, mfa_enabled=false, updated_at=now()
		WHERE id=$1 AND mfa_enabled=false`, id, secretEncrypted)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("mfa already enabled")
	}
	return nil
}

func (r *OperatorRepo) ConfirmMFA(ctx context.Context, id string, enabledAt time.Time) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET mfa_enabled=true, updated_at=now()
		WHERE id=$1 AND mfa_secret <> '' AND mfa_enabled=false`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("mfa already enabled or pending secret missing")
	}
	_ = enabledAt
	return nil
}

func (r *OperatorRepo) List(ctx context.Context, f platformcontrol.OperatorListFilter) (paging.Result[platformcontrol.OperatorAccount], error) {
	f.Params = f.Params.Normalize()
	where := []string{"1=1"}
	args := []any{}
	argn := 1
	if q := strings.TrimSpace(f.Q); q != "" {
		where = append(where, fmt.Sprintf("(email ILIKE '%%' || $%d || '%%' OR name ILIKE '%%' || $%d || '%%')", argn, argn))
		args = append(args, q)
		argn++
	}
	if st := strings.ToLower(strings.TrimSpace(f.Status)); st != "" {
		where = append(where, fmt.Sprintf("status = $%d", argn))
		args = append(args, st)
		argn++
	}
	w := strings.Join(where, " AND ")

	var total int
	if err := r.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM platform_operators WHERE `+w, args...).Scan(&total); err != nil {
		return paging.Result[platformcontrol.OperatorAccount]{}, err
	}

	q := fmt.Sprintf(`
		SELECT id, email, name, password_hash, roles, status, mfa_secret, mfa_enabled,
		       password_reset_required, created_at, updated_at, last_login_at
		FROM platform_operators
		WHERE %s
		ORDER BY created_at DESC, email ASC
		LIMIT $%d OFFSET $%d`, w, argn, argn+1)
	args = append(args, f.PageSize, f.Offset())
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return paging.Result[platformcontrol.OperatorAccount]{}, err
	}
	defer rows.Close()

	items := make([]platformcontrol.OperatorAccount, 0, f.PageSize)
	for rows.Next() {
		op, err := scanOperator(rows)
		if err != nil {
			return paging.Result[platformcontrol.OperatorAccount]{}, err
		}
		items = append(items, platformcontrol.ToAccount(op))
	}
	if err := rows.Err(); err != nil {
		return paging.Result[platformcontrol.OperatorAccount]{}, err
	}
	return paging.NewResult(items, total, f.Params), nil
}

func (r *OperatorRepo) Get(ctx context.Context, id string) (platformcontrol.OperatorAccount, error) {
	op, err := r.FindByID(ctx, id)
	if err != nil {
		return platformcontrol.OperatorAccount{}, err
	}
	return platformcontrol.ToAccount(op), nil
}

func (r *OperatorRepo) Create(ctx context.Context, in platformcontrol.CreateOperatorInput) (platformcontrol.OperatorAccount, error) {
	if err := platformcontrol.ValidateCreateOperator(in); err != nil {
		return platformcontrol.OperatorAccount{}, apperr.Validation(err.Error())
	}
	roles, msg := platformcontrol.NormalizeOperatorRoles(in.Roles)
	if msg != "" {
		return platformcontrol.OperatorAccount{}, apperr.Validation(msg, apperr.FieldIssue{Field: "roles", Issue: "invalid"})
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	name := strings.TrimSpace(in.Name)
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return platformcontrol.OperatorAccount{}, apperr.Internal("hash password", err)
	}
	id := ids.New("pop")
	now := time.Now().UTC()
	_, err = r.Pool.Exec(ctx, `
		INSERT INTO platform_operators (id, email, name, password_hash, roles, status, mfa_enabled, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,false,$7,$7)`,
		id, email, name, hash, roles, platformcontrol.StatusActive, now)
	if err != nil {
		if isUniqueViolation(err) {
			return platformcontrol.OperatorAccount{}, apperr.Conflict("email already exists")
		}
		return platformcontrol.OperatorAccount{}, apperr.Internal("create operator", err)
	}
	return platformcontrol.OperatorAccount{
		ID: id, Email: email, Name: name, Roles: roles,
		Status: platformcontrol.StatusActive, MFAEnabled: false,
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (r *OperatorRepo) Patch(ctx context.Context, id string, in platformcontrol.PatchOperatorInput) (platformcontrol.OperatorAccount, error) {
	op, err := r.FindByID(ctx, id)
	if err != nil {
		return platformcontrol.OperatorAccount{}, err
	}
	name := op.Name
	roles := append([]string(nil), op.Roles...)
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return platformcontrol.OperatorAccount{}, apperr.Validation("name is required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
	}
	if in.Roles != nil {
		normalized, msg := platformcontrol.NormalizeOperatorRoles(*in.Roles)
		if msg != "" {
			return platformcontrol.OperatorAccount{}, apperr.Validation(msg, apperr.FieldIssue{Field: "roles", Issue: "invalid"})
		}
		roles = normalized
	}
	resetRequired := op.PasswordResetRequired
	if in.ForcePasswordReset != nil {
		resetRequired = *in.ForcePasswordReset
	}
	_, err = r.Pool.Exec(ctx, `
		UPDATE platform_operators SET name=$2, roles=$3, password_reset_required=$4, updated_at=now() WHERE id=$1`,
		id, name, roles, resetRequired)
	if err != nil {
		return platformcontrol.OperatorAccount{}, apperr.Internal("patch operator", err)
	}
	return r.Get(ctx, id)
}

func (r *OperatorRepo) Disable(ctx context.Context, id string) (platformcontrol.OperatorAccount, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE platform_operators SET status=$2, updated_at=now()
		WHERE id=$1 AND status <> $2`, id, platformcontrol.StatusDisabled)
	if err != nil {
		return platformcontrol.OperatorAccount{}, apperr.Internal("disable operator", err)
	}
	if tag.RowsAffected() == 0 {
		op, getErr := r.Get(ctx, id)
		if getErr != nil {
			return platformcontrol.OperatorAccount{}, getErr
		}
		if strings.EqualFold(op.Status, platformcontrol.StatusDisabled) {
			return op, nil
		}
		return platformcontrol.OperatorAccount{}, apperr.NotFound("platform operator")
	}
	return r.Get(ctx, id)
}

func (r *OperatorRepo) CountActiveOwners(ctx context.Context) (int, error) {
	var n int
	err := r.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM platform_operators
		WHERE status = $1 AND $2 = ANY(roles)`,
		platformcontrol.StatusActive, platformcontrol.RoleOwner).Scan(&n)
	return n, err
}

func (r *OperatorRepo) scanOne(ctx context.Context, q string, arg any) (platformcontrol.Operator, error) {
	row := r.Pool.QueryRow(ctx, q, arg)
	op, err := scanOperator(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return platformcontrol.Operator{}, apperr.NotFound("platform operator")
		}
		return platformcontrol.Operator{}, err
	}
	return op, nil
}

type operatorScanner interface {
	Scan(dest ...any) error
}

func scanOperator(row operatorScanner) (platformcontrol.Operator, error) {
	var op platformcontrol.Operator
	var lastLogin *time.Time
	err := row.Scan(
		&op.ID, &op.Email, &op.Name, &op.PasswordHash, &op.Roles, &op.Status,
		&op.MFASecret, &op.MFAEnabled, &op.PasswordResetRequired,
		&op.CreatedAt, &op.UpdatedAt, &lastLogin,
	)
	if err != nil {
		return platformcontrol.Operator{}, err
	}
	op.LastLoginAt = lastLogin
	return op, nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}

var _ platformauth.OperatorStore = (*OperatorRepo)(nil)
var _ platformcontrol.OperatorDirectory = (*OperatorRepo)(nil)