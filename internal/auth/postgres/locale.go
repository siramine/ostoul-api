package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// LocaleRepo reads/writes users.locale.
type LocaleRepo struct{ Pool *pgxpool.Pool }

func (r *LocaleRepo) SetUserLocale(ctx context.Context, userID, locale string) error {
	_, err := r.Pool.Exec(ctx, `UPDATE users SET locale=$2 WHERE id=$1`, userID, locale)
	return err
}

func (r *LocaleRepo) GetUserLocale(ctx context.Context, userID string) (string, error) {
	var locale string
	err := r.Pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(locale,''), 'en') FROM users WHERE id=$1`, userID).Scan(&locale)
	return locale, err
}
