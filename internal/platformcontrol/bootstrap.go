package platformcontrol

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// BootstrapOptions for CreateOperator (CLI bootstrap only in MVP).
type BootstrapOptions struct {
	OperatorID string
	Email      string
	Name       string
	Password   string
	Roles      []string
}

// BootstrapResult of a successful operator bootstrap.
type BootstrapResult struct {
	OperatorID string
	Email      string
	Name       string
	Roles      []string
}

// ValidateBootstrap checks operator input before touching the database.
func ValidateBootstrap(opts BootstrapOptions) error {
	if strings.TrimSpace(opts.Email) == "" {
		return errors.New("email is required")
	}
	if !strings.Contains(opts.Email, "@") {
		return errors.New("email looks invalid")
	}
	if strings.TrimSpace(opts.Name) == "" {
		return errors.New("name is required")
	}
	if opts.Password == "password" || strings.EqualFold(opts.Password, "password") {
		return errors.New(`password "password" is never allowed (migration seed credential)`)
	}
	if utf8.RuneCountInString(opts.Password) < 12 {
		return errors.New("password must be at least 12 characters")
	}
	roles := normalizeRoles(opts.Roles)
	if len(roles) == 0 {
		return nil
	}
	for _, r := range roles {
		if !ValidRole(r) {
			return fmt.Errorf("invalid role %q (PlatformOwner, PlatformBilling, PlatformSupport, or PlatformOps)", r)
		}
	}
	return nil
}

// CreateOperator inserts the first (or additional) platform operator. Idempotent on email.
func CreateOperator(ctx context.Context, pool *pgxpool.Pool, opts BootstrapOptions) (BootstrapResult, error) {
	if err := ValidateBootstrap(opts); err != nil {
		return BootstrapResult{}, err
	}
	operatorID := strings.TrimSpace(opts.OperatorID)
	if operatorID == "" {
		operatorID = ids.New("pop")
	}
	email := strings.ToLower(strings.TrimSpace(opts.Email))
	name := strings.TrimSpace(opts.Name)
	roles := normalizeRoles(opts.Roles)
	if len(roles) == 0 {
		roles = []string{RoleOwner}
	}
	hash, err := auth.HashPassword(opts.Password)
	if err != nil {
		return BootstrapResult{}, fmt.Errorf("hash password: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return BootstrapResult{}, err
	}
	defer tx.Rollback(ctx)

	var exists int
	err = tx.QueryRow(ctx, `SELECT 1 FROM platform_operators WHERE lower(email)=$1`, email).Scan(&exists)
	if err == nil {
		return BootstrapResult{}, ErrEmailExists
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return BootstrapResult{}, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO platform_operators (id, email, name, password_hash, roles, status, mfa_enabled)
		VALUES ($1,$2,$3,$4,$5,$6,false)`,
		operatorID, email, name, hash, roles, StatusActive)
	if err != nil {
		return BootstrapResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return BootstrapResult{}, err
	}
	return BootstrapResult{
		OperatorID: operatorID,
		Email:      email,
		Name:       name,
		Roles:      roles,
	}, nil
}

func normalizeRoles(roles []string) []string {
	if len(roles) == 0 {
		return nil
	}
	out := make([]string, 0, len(roles))
	seen := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		r = NormalizeRole(r)
		if r == "" {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	return out
}
