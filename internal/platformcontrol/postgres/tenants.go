package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// TenantRepo is the platform cross-tenant directory read-model.
// Every query that returns tenant-scoped rows still filters by tenant_id.
type TenantRepo struct{ Pool *pgxpool.Pool }

var _ platformcontrol.TenantDirectory = (*TenantRepo)(nil)

const tenantSummarySelect = `
	t.id,
	t.name,
	COALESCE(NULLIF(lower(t.plan), ''), 'starter') AS plan,
	COALESCE(sub.status, 'active') AS status,
	t.created_at,
	COALESCE(t.country_code, '') AS country_code,
	COALESCE(t.timezone, 'UTC') AS timezone,
	COALESCE(t.default_locale, 'en') AS default_locale,
	COALESCE(t.currency, '') AS currency,
	COALESCE(t.internal_notes, '') AS internal_notes,
	COALESCE(vc.vehicles, 0)::int AS vehicles,
	COALESCE(dc.devices, 0)::int AS devices,
	COALESCE(uc.users, 0)::int AS users,
	COALESCE(dc.online_devices, 0)::int AS online_devices,
	COALESCE(dc.offline_devices, 0)::int AS offline_devices,
	NULLIF(act.last_activity_at, '-infinity'::timestamptz) AS last_activity_at
`

const tenantSummaryFrom = `
	FROM tenants t
	LEFT JOIN subscriptions sub ON sub.tenant_id = t.id
	LEFT JOIN LATERAL (
		SELECT COUNT(*)::int AS vehicles
		FROM vehicles v
		WHERE v.tenant_id = t.id
	) vc ON true
	LEFT JOIN LATERAL (
		SELECT
			COUNT(*)::int AS devices,
			COUNT(*) FILTER (WHERE d.deleted_at IS NULL AND d.state = 'online')::int AS online_devices,
			COUNT(*) FILTER (WHERE d.deleted_at IS NULL AND d.state IS DISTINCT FROM 'online')::int AS offline_devices
		FROM devices d
		WHERE d.tenant_id = t.id AND d.deleted_at IS NULL
	) dc ON true
	LEFT JOIN LATERAL (
		SELECT COUNT(*)::int AS users
		FROM org_users ou
		WHERE ou.tenant_id = t.id AND lower(ou.status) NOT IN ('erased', 'disabled')
	) uc ON true
	LEFT JOIN LATERAL (
		SELECT GREATEST(
			COALESCE((SELECT MAX(d.last_message_at) FROM devices d WHERE d.tenant_id = t.id AND d.deleted_at IS NULL), '-infinity'::timestamptz),
			COALESCE((SELECT MAX(ae.occurred_at) FROM audit_entries ae WHERE ae.tenant_id = t.id), '-infinity'::timestamptz),
			COALESCE((
				SELECT MAX(u.created_at) FROM users u
				JOIN tenant_memberships tm ON tm.user_id = u.id AND tm.tenant_id = t.id
			), '-infinity'::timestamptz)
		) AS last_activity_at
	) act ON true
`

func (r *TenantRepo) List(ctx context.Context, f platformcontrol.ListTenantsFilter) (paging.Result[platformcontrol.TenantSummary], error) {
	f.Params = f.Params.Normalize()
	args := []any{}
	where := []string{"true"}
	argN := 1

	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, fmt.Sprintf("(t.name ILIKE $%d OR t.id ILIKE $%d)", argN, argN))
		args = append(args, "%"+q+"%")
		argN++
	}
	if status := strings.TrimSpace(strings.ToLower(f.Status)); status != "" && strings.TrimSpace(strings.ToLower(f.BillingAlert)) == "" {
		where = append(where, fmt.Sprintf("lower(COALESCE(sub.status, 'active')) = $%d", argN))
		args = append(args, status)
		argN++
	}
	switch strings.TrimSpace(strings.ToLower(f.BillingAlert)) {
	case "past_due":
		where = append(where, "lower(COALESCE(sub.status, 'active')) = 'past_due'")
	case "suspended":
		where = append(where, "lower(COALESCE(sub.status, 'active')) = 'suspended'")
	case "trial_ending":
		where = append(where, "lower(COALESCE(sub.status, 'active')) = 'trialing'")
		where = append(where, "sub.trial_ends_at IS NOT NULL")
		where = append(where, "sub.trial_ends_at > now()")
		where = append(where, "sub.trial_ends_at <= now() + interval '7 days'")
	}
	if plan := strings.TrimSpace(strings.ToLower(f.Plan)); plan != "" {
		plan = billing.NormalizePlan(plan)
		where = append(where, fmt.Sprintf("lower(COALESCE(NULLIF(t.plan, ''), 'starter')) = $%d", argN))
		args = append(args, plan)
		argN++
	}
	whereSQL := strings.Join(where, " AND ")
	orderSQL := tenantSortSQL(f.Sort)

	var total int
	countSQL := fmt.Sprintf(`
		SELECT count(*)
		FROM tenants t
		LEFT JOIN subscriptions sub ON sub.tenant_id = t.id
		WHERE %s`, whereSQL)
	if err := r.Pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return paging.Result[platformcontrol.TenantSummary]{}, err
	}

	listArgs := append(append([]any{}, args...), f.PageSize, f.Offset())
	listSQL := fmt.Sprintf(`
		SELECT %s
		%s
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`,
		tenantSummarySelect, tenantSummaryFrom, whereSQL, orderSQL, argN, argN+1)

	rows, err := r.Pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return paging.Result[platformcontrol.TenantSummary]{}, err
	}
	defer rows.Close()

	items := make([]platformcontrol.TenantSummary, 0, f.PageSize)
	for rows.Next() {
		sum, err := scanTenantSummary(rows)
		if err != nil {
			return paging.Result[platformcontrol.TenantSummary]{}, err
		}
		// Directory list omits operator-only notes.
		sum.InternalNotes = ""
		items = append(items, sum)
	}
	if err := rows.Err(); err != nil {
		return paging.Result[platformcontrol.TenantSummary]{}, err
	}
	return paging.NewResult(items, total, f.Params), nil
}

func (r *TenantRepo) Get(ctx context.Context, tenantID string) (platformcontrol.TenantSummary, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return platformcontrol.TenantSummary{}, apperr.NotFound("tenant")
	}
	row := r.Pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT %s
		%s
		WHERE t.id = $1`, tenantSummarySelect, tenantSummaryFrom), tenantID)
	sum, err := scanTenantSummary(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return platformcontrol.TenantSummary{}, apperr.NotFound("tenant")
		}
		return platformcontrol.TenantSummary{}, err
	}
	return sum, nil
}

func (r *TenantRepo) Patch(ctx context.Context, tenantID string, in platformcontrol.TenantPatch) (platformcontrol.TenantSummary, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return platformcontrol.TenantSummary{}, apperr.NotFound("tenant")
	}
	if err := validateTenantPatch(in); err != nil {
		return platformcontrol.TenantSummary{}, err
	}

	sets := make([]string, 0, 6)
	args := []any{tenantID}
	argN := 2

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return platformcontrol.TenantSummary{}, apperr.Validation("name is required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		sets = append(sets, fmt.Sprintf("name = $%d", argN))
		args = append(args, name)
		argN++
	}
	if in.CountryCode != nil {
		cc := strings.ToUpper(strings.TrimSpace(*in.CountryCode))
		sets = append(sets, fmt.Sprintf("country_code = $%d", argN))
		args = append(args, cc)
		argN++
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if tz == "" {
			tz = "UTC"
		}
		sets = append(sets, fmt.Sprintf("timezone = $%d", argN))
		args = append(args, tz)
		argN++
	}
	if in.DefaultLocale != nil {
		loc := strings.ToLower(strings.TrimSpace(*in.DefaultLocale))
		sets = append(sets, fmt.Sprintf("default_locale = $%d", argN))
		args = append(args, loc)
		argN++
	}
	if in.Currency != nil {
		cur := strings.ToUpper(strings.TrimSpace(*in.Currency))
		sets = append(sets, fmt.Sprintf("currency = $%d", argN))
		args = append(args, cur)
		argN++
	}
	if in.InternalNotes != nil {
		sets = append(sets, fmt.Sprintf("internal_notes = $%d", argN))
		args = append(args, *in.InternalNotes)
		argN++
	}
	if len(sets) == 0 {
		return r.Get(ctx, tenantID)
	}

	tag, err := r.Pool.Exec(ctx, fmt.Sprintf(`UPDATE tenants SET %s WHERE id = $1`, strings.Join(sets, ", ")), args...)
	if err != nil {
		return platformcontrol.TenantSummary{}, err
	}
	if tag.RowsAffected() == 0 {
		return platformcontrol.TenantSummary{}, apperr.NotFound("tenant")
	}
	return r.Get(ctx, tenantID)
}

func validateTenantPatch(in platformcontrol.TenantPatch) error {
	if in.DefaultLocale != nil {
		loc := strings.ToLower(strings.TrimSpace(*in.DefaultLocale))
		switch loc {
		case "en", "fr", "ar":
		default:
			return apperr.Validation("defaultLocale must be en, fr, or ar", apperr.FieldIssue{Field: "defaultLocale", Issue: "invalid"})
		}
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if tz != "" {
			if _, err := time.LoadLocation(tz); err != nil {
				return apperr.Validation("timezone must be a valid IANA timezone", apperr.FieldIssue{Field: "timezone", Issue: "invalid"})
			}
		}
	}
	if in.CountryCode != nil {
		cc := strings.TrimSpace(*in.CountryCode)
		if cc != "" && (len(cc) != 2 || !isAlphaASCII(cc)) {
			return apperr.Validation("countryCode must be ISO 3166-1 alpha-2", apperr.FieldIssue{Field: "countryCode", Issue: "invalid"})
		}
	}
	if in.Currency != nil {
		cur := strings.TrimSpace(*in.Currency)
		if cur != "" && (len(cur) != 3 || !isAlphaASCII(cur)) {
			return apperr.Validation("currency must be ISO 4217", apperr.FieldIssue{Field: "currency", Issue: "invalid"})
		}
	}
	return nil
}

func isAlphaASCII(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}

func (r *TenantRepo) ListAudit(ctx context.Context, tenantID string, f platformcontrol.AuditListFilter) (paging.Result[platformcontrol.TenantAuditEntry], error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return paging.Result[platformcontrol.TenantAuditEntry]{}, apperr.NotFound("tenant")
	}
	f.Params = f.Params.Normalize()
	args := []any{tenantID}
	where := []string{"tenant_id = $1"}
	argN := 2

	if action := strings.TrimSpace(f.Action); action != "" {
		where = append(where, fmt.Sprintf("action = $%d", argN))
		args = append(args, action)
		argN++
	}
	if actor := strings.TrimSpace(f.Actor); actor != "" {
		where = append(where, fmt.Sprintf("actor ILIKE $%d", argN))
		args = append(args, "%"+actor+"%")
		argN++
	}
	if entity := strings.TrimSpace(f.Entity); entity != "" {
		where = append(where, fmt.Sprintf("entity ILIKE $%d", argN))
		args = append(args, "%"+entity+"%")
		argN++
	}
	if f.From != nil && !f.From.IsZero() {
		where = append(where, fmt.Sprintf("occurred_at >= $%d", argN))
		args = append(args, f.From.UTC())
		argN++
	}
	if f.To != nil && !f.To.IsZero() {
		where = append(where, fmt.Sprintf("occurred_at <= $%d", argN))
		args = append(args, f.To.UTC())
		argN++
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.Pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM audit_entries WHERE %s`, whereSQL), args...).Scan(&total); err != nil {
		return paging.Result[platformcontrol.TenantAuditEntry]{}, err
	}

	listArgs := append(append([]any{}, args...), f.PageSize, f.Offset())
	rows, err := r.Pool.Query(ctx, fmt.Sprintf(`
		SELECT id, tenant_id, actor, action, entity, time, ip
		FROM audit_entries
		WHERE %s
		ORDER BY occurred_at DESC NULLS LAST, time DESC
		LIMIT $%d OFFSET $%d`, whereSQL, argN, argN+1), listArgs...)
	if err != nil {
		return paging.Result[platformcontrol.TenantAuditEntry]{}, err
	}
	defer rows.Close()

	items := make([]platformcontrol.TenantAuditEntry, 0, f.PageSize)
	for rows.Next() {
		var a platformcontrol.TenantAuditEntry
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Actor, &a.Action, &a.Entity, &a.Time, &a.IP); err != nil {
			return paging.Result[platformcontrol.TenantAuditEntry]{}, err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return paging.Result[platformcontrol.TenantAuditEntry]{}, err
	}
	return paging.NewResult(items, total, f.Params), nil
}

func (r *TenantRepo) PendingDLQCount(ctx context.Context, tenantID string) (int, error) {
	var n int
	err := r.Pool.QueryRow(ctx, `
		SELECT count(*)::int FROM event_dlq
		WHERE tenant_id = $1 AND COALESCE(status, 'pending') = 'pending'`, tenantID).Scan(&n)
	return n, err
}

func (r *TenantRepo) LastDeviceMessageAt(ctx context.Context, tenantID string) (*time.Time, error) {
	var at *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT MAX(last_message_at) FROM devices
		WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantID).Scan(&at)
	if err != nil {
		return nil, err
	}
	return at, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanTenantSummary(row scannable) (platformcontrol.TenantSummary, error) {
	var (
		sum            platformcontrol.TenantSummary
		lastActivityAt *time.Time
	)
	err := row.Scan(
		&sum.ID,
		&sum.Name,
		&sum.Plan,
		&sum.Status,
		&sum.CreatedAt,
		&sum.CountryCode,
		&sum.Timezone,
		&sum.DefaultLocale,
		&sum.Currency,
		&sum.InternalNotes,
		&sum.Counts.Vehicles,
		&sum.Counts.Devices,
		&sum.Counts.Users,
		&sum.Counts.OnlineDevices,
		&sum.Counts.OfflineDevices,
		&lastActivityAt,
	)
	if err != nil {
		return platformcontrol.TenantSummary{}, err
	}
	sum.Plan = billing.NormalizePlan(sum.Plan)
	sum.LastActivityAt = lastActivityAt
	limits := billing.LimitsForPlan(sum.Plan)
	sum.QuotaUtilization = platformcontrol.QuotaUtilization{
		Vehicles: platformcontrol.QuotaRatio(sum.Counts.Vehicles, limits.MaxVehicles),
		Devices:  platformcontrol.QuotaRatio(sum.Counts.Devices, limits.MaxDevices),
		Seats:    platformcontrol.QuotaRatio(sum.Counts.Users, limits.MaxSeats),
	}
	return sum, nil
}

func tenantSortSQL(sort string) string {
	raw := strings.TrimSpace(sort)
	desc := false
	s := raw
	switch {
	case strings.HasPrefix(s, "-"):
		desc = true
		s = strings.TrimPrefix(s, "-")
	case strings.HasPrefix(s, "+"):
		s = strings.TrimPrefix(s, "+")
	case s == "" || strings.EqualFold(s, "createdAt") || strings.EqualFold(s, "lastActivity"):
		// Spec default fields: newest / most recent first when no direction given.
		desc = true
	}
	col := "t.created_at"
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "name":
		col = "lower(t.name)"
		if raw == "name" {
			desc = false // alphabetical ascending by default
		}
	case "lastactivity", "last_activity", "lastactivityat":
		col = "act.last_activity_at"
	case "createdat", "created_at", "":
		col = "t.created_at"
	}
	dir := "ASC"
	if desc {
		dir = "DESC"
	}
	return fmt.Sprintf("%s %s NULLS LAST, t.id ASC", col, dir)
}
