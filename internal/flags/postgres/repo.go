package postgres

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// FlagRepo reads feature_flags for runtime gates.
type FlagRepo struct{ Pool *pgxpool.Pool }

// FlagEnabled implements flags.Lookup. Matching is case-insensitive on name;
// any env row with the name counts (prefer enabled=true if multiple).
func (r *FlagRepo) FlagEnabled(ctx context.Context, tenantID, name string) (enabled bool, found bool, err error) {
	name = strings.TrimSpace(name)
	if name == "" || tenantID == "" {
		return false, false, nil
	}
	err = r.Pool.QueryRow(ctx, `
		SELECT enabled FROM feature_flags
		WHERE tenant_id=$1 AND lower(name)=lower($2)
		ORDER BY enabled DESC
		LIMIT 1`, tenantID, name).Scan(&enabled)
	if err != nil {
		return false, false, nil
	}
	return enabled, true, nil
}
