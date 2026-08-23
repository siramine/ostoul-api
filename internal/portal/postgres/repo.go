package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/portal"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Service persists tenant portal settings and syncs tenants.default_locale.
type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) GetSettings(ctx context.Context, tenantID string) (portal.Settings, error) {
	out := portal.DefaultSettings()
	var locale string
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(NULLIF(default_locale,''), 'en') FROM tenants WHERE id=$1`, tenantID).Scan(&locale)
	if errors.Is(err, pgx.ErrNoRows) {
		return portal.Settings{}, apperr.NotFound("organization")
	}
	if err != nil {
		return portal.Settings{}, err
	}
	out.DefaultLocale = locale

	var updated time.Time
	err = s.Pool.QueryRow(ctx, `
		SELECT visibility_hours, location_precision_m, show_pod, show_vehicle_approx,
		       show_customer_name, show_eta_window, updated_at
		FROM tenant_portal_settings WHERE tenant_id=$1`, tenantID).Scan(
		&out.VisibilityHours, &out.LocationPrecisionM, &out.ShowPOD, &out.ShowVehicleApprox,
		&out.ShowCustomerName, &out.ShowETAWindow, &updated,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return portal.Settings{}, err
	}
	out.UpdatedAt = updated.UTC()
	return out, nil
}

func (s *Service) PatchSettings(ctx context.Context, tenantID string, in portal.PatchInput) (portal.Settings, error) {
	cur, err := s.GetSettings(ctx, tenantID)
	if err != nil {
		return portal.Settings{}, err
	}
	if in.DefaultLocale != nil {
		loc, err := portal.NormalizeLocale(*in.DefaultLocale)
		if err != nil {
			return portal.Settings{}, err
		}
		cur.DefaultLocale = loc
	}
	if in.VisibilityHours != nil {
		h := *in.VisibilityHours
		if h <= 0 {
			h = trackinglinks.DefaultVisibilityHours
		}
		if h > trackinglinks.MaxVisibilityHours {
			h = trackinglinks.MaxVisibilityHours
		}
		cur.VisibilityHours = h
	}
	if in.LocationPrecisionM != nil {
		p := *in.LocationPrecisionM
		if p <= 0 {
			p = trackinglinks.DefaultPrecisionM
		}
		if p < trackinglinks.MinPrecisionM {
			p = trackinglinks.MinPrecisionM
		}
		if p > trackinglinks.MaxPrecisionM {
			p = trackinglinks.MaxPrecisionM
		}
		cur.LocationPrecisionM = p
	}
	if in.ShowPOD != nil {
		cur.ShowPOD = *in.ShowPOD
	}
	if in.ShowVehicleApprox != nil {
		cur.ShowVehicleApprox = *in.ShowVehicleApprox
	}
	if in.ShowCustomerName != nil {
		cur.ShowCustomerName = *in.ShowCustomerName
	}
	if in.ShowETAWindow != nil {
		cur.ShowETAWindow = *in.ShowETAWindow
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return portal.Settings{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `UPDATE tenants SET default_locale=$2 WHERE id=$1`, tenantID, cur.DefaultLocale)
	if err != nil {
		return portal.Settings{}, err
	}
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `
		INSERT INTO tenant_portal_settings (
			tenant_id, visibility_hours, location_precision_m, show_pod, show_vehicle_approx,
			show_customer_name, show_eta_window, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id) DO UPDATE SET
			visibility_hours = EXCLUDED.visibility_hours,
			location_precision_m = EXCLUDED.location_precision_m,
			show_pod = EXCLUDED.show_pod,
			show_vehicle_approx = EXCLUDED.show_vehicle_approx,
			show_customer_name = EXCLUDED.show_customer_name,
			show_eta_window = EXCLUDED.show_eta_window,
			updated_at = EXCLUDED.updated_at`,
		tenantID, cur.VisibilityHours, cur.LocationPrecisionM, cur.ShowPOD, cur.ShowVehicleApprox,
		cur.ShowCustomerName, cur.ShowETAWindow, now,
	)
	if err != nil {
		return portal.Settings{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return portal.Settings{}, err
	}
	cur.UpdatedAt = now
	return cur, nil
}
