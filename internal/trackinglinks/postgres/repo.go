package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service persists tracking links and builds public views.
type Service struct {
	Pool *pgxpool.Pool
	// Routing is optional OSRM client for public track road geometry (nil = omit polyline).
	Routing routing.Client
	// GeometryCacheTTL mirrors OSTOUL_OSRM_GEOMETRY_TTL_SEC (default 120s when unset).
	GeometryCacheTTL time.Duration

	routeCache *ttlcache.Cache[[][]float64]
}

func (s *Service) ensureRouteCache() {
	if s.routeCache != nil {
		return
	}
	ttl := s.GeometryCacheTTL
	if ttl <= 0 {
		ttl = 120 * time.Second
	}
	s.routeCache = ttlcache.New[[][]float64](ttl)
}

// InvalidateRouteCache drops public-track geometry for a job (assign / reorder / complete).
func (s *Service) InvalidateRouteCache(tenantID, jobID string) {
	s.ensureRouteCache()
	s.routeCache.DeletePrefix(tenantID + "|" + jobID + "|")
}

func (s *Service) Create(ctx context.Context, tenantID, jobID, actorID string, in trackinglinks.CreateInput) (trackinglinks.Link, error) {
	var exists bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM jobs WHERE id=$1 AND tenant_id=$2)`, jobID, tenantID).Scan(&exists); err != nil {
		return trackinglinks.Link{}, err
	}
	if !exists {
		return trackinglinks.Link{}, apperr.NotFound("job")
	}
	now := time.Now().UTC()
	in = trackinglinks.NormalizeCreate(in, now)
	raw, err := trackinglinks.NewRawToken()
	if err != nil {
		return trackinglinks.Link{}, apperr.Internal("token generation failed", err)
	}
	showPOD := true
	if in.ShowPOD != nil {
		showPOD = *in.ShowPOD
	}
	showVeh := true
	if in.ShowVehicleApprox != nil {
		showVeh = *in.ShowVehicleApprox
	}
	link := trackinglinks.Link{
		ID:                 ids.New("trl"),
		TenantID:           tenantID,
		JobID:              jobID,
		CreatedBy:          actorID,
		CreatedAt:          now,
		ExpiresAt:          in.ExpiresAt.UTC(),
		VisibilityHours:    in.VisibilityHours,
		LocationPrecisionM: in.LocationPrecisionM,
		ShowPOD:            showPOD,
		ShowVehicleApprox:  showVeh,
		Label:              in.Label,
		Token:              raw,
		URLPath:            "/t/" + raw,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO tracking_links (
			id, tenant_id, job_id, token_hash, created_by, created_at, expires_at,
			visibility_hours, location_precision_m, show_pod, show_vehicle_approx, label
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		link.ID, tenantID, jobID, trackinglinks.HashToken(raw), actorID, now, link.ExpiresAt,
		link.VisibilityHours, link.LocationPrecisionM, link.ShowPOD, link.ShowVehicleApprox, link.Label,
	)
	if err != nil {
		return trackinglinks.Link{}, err
	}
	return link, nil
}

func (s *Service) List(ctx context.Context, tenantID, jobID string) ([]trackinglinks.Link, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, job_id, created_by, created_at, expires_at, revoked_at,
		       visibility_hours, location_precision_m, show_pod, show_vehicle_approx, label
		FROM tracking_links
		WHERE tenant_id=$1 AND job_id=$2
		ORDER BY created_at DESC`, tenantID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]trackinglinks.Link, 0)
	for rows.Next() {
		var l trackinglinks.Link
		if err := rows.Scan(
			&l.ID, &l.TenantID, &l.JobID, &l.CreatedBy, &l.CreatedAt, &l.ExpiresAt, &l.RevokedAt,
			&l.VisibilityHours, &l.LocationPrecisionM, &l.ShowPOD, &l.ShowVehicleApprox, &l.Label,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) Revoke(ctx context.Context, tenantID, linkID string) (trackinglinks.Link, error) {
	now := time.Now().UTC()
	row := s.Pool.QueryRow(ctx, `
		UPDATE tracking_links SET revoked_at=$3
		WHERE id=$1 AND tenant_id=$2 AND revoked_at IS NULL
		RETURNING id, tenant_id, job_id, created_by, created_at, expires_at, revoked_at,
		          visibility_hours, location_precision_m, show_pod, show_vehicle_approx, label`,
		linkID, tenantID, now)
	var l trackinglinks.Link
	err := row.Scan(
		&l.ID, &l.TenantID, &l.JobID, &l.CreatedBy, &l.CreatedAt, &l.ExpiresAt, &l.RevokedAt,
		&l.VisibilityHours, &l.LocationPrecisionM, &l.ShowPOD, &l.ShowVehicleApprox, &l.Label,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return trackinglinks.Link{}, apperr.NotFound("tracking link")
	}
	if err != nil {
		return trackinglinks.Link{}, err
	}
	return l, nil
}

func (s *Service) PublicView(ctx context.Context, rawToken string) (trackinglinks.PublicView, error) {
	link, err := s.resolveActive(ctx, rawToken)
	if err != nil {
		return trackinglinks.PublicView{}, err
	}
	_ = s.recordView(ctx, link)

	var tenantName, reference, customerName, status, vehicleID string
	var reportHeader, reportFooter, logoKey, localeDefault string
	var showCustomerName, showETAWindow bool
	err = s.Pool.QueryRow(ctx, `
		SELECT t.name, j.reference, j.customer_name, j.status, COALESCE(j.vehicle_id, ''),
		       COALESCE(t.report_header, ''), COALESCE(t.report_footer, ''), COALESCE(t.logo_storage_key, ''),
		       COALESCE(NULLIF(t.default_locale,''), 'en'),
		       COALESCE(ps.show_customer_name, true), COALESCE(ps.show_eta_window, true)
		FROM tracking_links tl
		JOIN jobs j ON j.id = tl.job_id AND j.tenant_id = tl.tenant_id
		JOIN tenants t ON t.id = tl.tenant_id
		LEFT JOIN tenant_portal_settings ps ON ps.tenant_id = tl.tenant_id
		WHERE tl.id=$1`, link.ID).Scan(
		&tenantName, &reference, &customerName, &status, &vehicleID,
		&reportHeader, &reportFooter, &logoKey, &localeDefault,
		&showCustomerName, &showETAWindow,
	)
	if err != nil {
		return trackinglinks.PublicView{}, publicNotFound()
	}
	if !showCustomerName {
		customerName = ""
	}

	stopRows, err := s.Pool.Query(ctx, `
		SELECT seq, kind, address, status, eta_at, window_end, completed_at,
		       COALESCE(lat, 0), COALESCE(lng, 0),
		       EXISTS(SELECT 1 FROM job_pods p WHERE p.stop_id = job_stops.id AND p.tenant_id = job_stops.tenant_id)
		FROM job_stops
		WHERE tenant_id=$1 AND job_id=$2
		ORDER BY seq ASC`, link.TenantID, link.JobID)
	if err != nil {
		return trackinglinks.PublicView{}, err
	}
	defer stopRows.Close()

	view := trackinglinks.PublicView{
		TenantName:    tenantName,
		Reference:     reference,
		CustomerName:  customerName,
		Status:        status,
		Stops:         make([]trackinglinks.PublicStop, 0),
		ExpiresAt:     link.ExpiresAt,
		PODAvailable:  false,
		LocaleDefault: localeDefault,
	}
	if reportHeader != "" || reportFooter != "" || logoKey != "" {
		brand := &trackinglinks.PublicBranding{
			ReportHeader: reportHeader,
			ReportFooter: reportFooter,
			HasLogo:      logoKey != "",
		}
		if brand.HasLogo {
			brand.LogoURL = "/api/v1/public/track/" + rawToken + "/logo"
		}
		view.Branding = brand
	}
	remainingStops := make([]routing.LatLng, 0)
	var earliest, latest *time.Time
	now := time.Now().UTC()
	for stopRows.Next() {
		var st trackinglinks.PublicStop
		var hasPOD bool
		var stopLat, stopLng float64
		if err := stopRows.Scan(&st.Seq, &st.Kind, &st.Address, &st.Status, &st.EtaAt, &st.WindowEnd, &st.CompletedAt, &stopLat, &stopLng, &hasPOD); err != nil {
			return trackinglinks.PublicView{}, err
		}
		st.HasPOD = hasPOD && link.ShowPOD && status == dispatch.StatusCompleted
		if st.HasPOD {
			view.PODAvailable = true
		}
		if st.WindowEnd != nil && st.WindowEnd.Before(now) &&
			st.Status != dispatch.StopCompleted && st.Status != dispatch.StopSkipped {
			view.DelayNotice = "One or more stops are past their delivery window"
		}
		if st.EtaAt != nil && (st.Status == dispatch.StopPending || st.Status == dispatch.StopEnRoute || st.Status == dispatch.StopArrived) {
			if earliest == nil || st.EtaAt.Before(*earliest) {
				t := *st.EtaAt
				earliest = &t
			}
			if latest == nil || st.EtaAt.After(*latest) {
				t := *st.EtaAt
				latest = &t
			}
		}
		if st.Status != dispatch.StopCompleted && st.Status != dispatch.StopSkipped && st.Status != dispatch.StopFailed &&
			!(stopLat == 0 && stopLng == 0) {
			remainingStops = append(remainingStops, routing.LatLng{Lat: stopLat, Lng: stopLng})
		}
		view.Stops = append(view.Stops, st)
	}
	if err := stopRows.Err(); err != nil {
		return trackinglinks.PublicView{}, err
	}
	if showETAWindow && earliest != nil {
		lo := earliest.Add(-15 * time.Minute)
		hi := earliest.Add(15 * time.Minute)
		if latest != nil && latest.After(hi) {
			hi = latest.Add(15 * time.Minute)
		}
		view.ETAEarliest = &lo
		view.ETALatest = &hi
	}

	var vehicleLat, vehicleLng float64
	var haveVehicle bool
	if link.ShowVehicleApprox && vehicleID != "" &&
		status != dispatch.StatusCompleted && status != dispatch.StatusCancelled && status != dispatch.StatusFailed {
		var lat, lng sql.NullFloat64
		var updated sql.NullTime
		_ = s.Pool.QueryRow(ctx, `
			SELECT lat, lng, updated_at FROM vehicle_current_state
			WHERE tenant_id=$1 AND vehicle_id=$2 AND lat IS NOT NULL AND lng IS NOT NULL`,
			link.TenantID, vehicleID).Scan(&lat, &lng, &updated)
		if lat.Valid && lng.Valid {
			vehicleLat, vehicleLng = lat.Float64, lng.Float64
			haveVehicle = true
			slat, slng := trackinglinks.SnapCoordinate(vehicleLat, vehicleLng, link.LocationPrecisionM)
			va := &trackinglinks.PublicVehicleApprox{Lat: slat, Lng: slng}
			if updated.Valid {
				va.UpdatedAt = updated.Time.UTC()
			}
			view.Vehicle = va
		}
	}

	s.attachPublicRoute(ctx, &view, link.TenantID, link.JobID, link.LocationPrecisionM, haveVehicle, vehicleLat, vehicleLng, remainingStops)
	return view, nil
}

// attachPublicRoute adds snapped free-flow geometry when OSRM is available (never fails the view).
func (s *Service) attachPublicRoute(
	ctx context.Context,
	view *trackinglinks.PublicView,
	tenantID, jobID string,
	precisionM int,
	haveVehicle bool,
	vehicleLat, vehicleLng float64,
	remaining []routing.LatLng,
) {
	if view == nil {
		return
	}
	if view.Status == dispatch.StatusCompleted || view.Status == dispatch.StatusCancelled || view.Status == dispatch.StatusFailed {
		return
	}
	s.ensureRouteCache()
	geom := trackinglinks.ResolvePublicRouteGeometry(
		ctx, s.routeCache, s.Routing, tenantID, jobID, precisionM,
		haveVehicle, vehicleLat, vehicleLng, remaining,
	)
	if len(geom) < 2 {
		return
	}
	view.RouteGeometry = geom
	view.RouteSource = "osrm"
	view.FreeFlow = true
}

func (s *Service) PublicLogo(ctx context.Context, rawToken string) (string, error) {
	link, err := s.resolveActive(ctx, rawToken)
	if err != nil {
		return "", err
	}
	var key string
	err = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(logo_storage_key, '') FROM tenants WHERE id=$1`, link.TenantID).Scan(&key)
	if err != nil {
		return "", publicNotFound()
	}
	if key == "" {
		return "", publicNotFound()
	}
	return key, nil
}

func (s *Service) PublicPOD(ctx context.Context, rawToken, kind string) (string, string, error) {
	if kind != "photo" && kind != "signature" {
		return "", "", publicNotFound()
	}
	link, err := s.resolveActive(ctx, rawToken)
	if err != nil {
		return "", "", err
	}
	if !link.ShowPOD {
		return "", "", publicNotFound()
	}
	var status string
	_ = s.Pool.QueryRow(ctx, `SELECT status FROM jobs WHERE id=$1 AND tenant_id=$2`, link.JobID, link.TenantID).Scan(&status)
	if status != dispatch.StatusCompleted {
		return "", "", publicNotFound()
	}
	var key string
	err = s.Pool.QueryRow(ctx, `
		SELECT CASE WHEN $3='photo' THEN photo_key ELSE signature_key END
		FROM job_pods
		WHERE tenant_id=$1 AND job_id=$2
		  AND CASE WHEN $3='photo' THEN photo_key ELSE signature_key END <> ''
		ORDER BY captured_at DESC
		LIMIT 1`, link.TenantID, link.JobID, kind).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) || key == "" {
		return "", "", publicNotFound()
	}
	if err != nil {
		return "", "", err
	}
	ct := "image/png"
	if kind == "photo" {
		ct = "image/jpeg"
	}
	return key, ct, nil
}

type resolvedLink struct {
	ID                 string
	TenantID           string
	JobID              string
	ExpiresAt          time.Time
	ShowPOD            bool
	ShowVehicleApprox  bool
	LocationPrecisionM int
}

func (s *Service) resolveActive(ctx context.Context, rawToken string) (resolvedLink, error) {
	rawToken = truncateToken(rawToken)
	if rawToken == "" {
		return resolvedLink{}, publicNotFound()
	}
	hash := trackinglinks.HashToken(rawToken)
	var l resolvedLink
	var revoked sql.NullTime
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, job_id, expires_at, revoked_at, show_pod, show_vehicle_approx, location_precision_m
		FROM tracking_links WHERE token_hash=$1`, hash).Scan(
		&l.ID, &l.TenantID, &l.JobID, &l.ExpiresAt, &revoked, &l.ShowPOD, &l.ShowVehicleApprox, &l.LocationPrecisionM,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return resolvedLink{}, publicNotFound()
	}
	if err != nil {
		return resolvedLink{}, err
	}
	now := time.Now().UTC()
	if revoked.Valid || !l.ExpiresAt.After(now) {
		return resolvedLink{}, publicNotFound()
	}
	return l, nil
}

func (s *Service) recordView(ctx context.Context, link resolvedLink) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO tracking_link_views (id, link_id, tenant_id, viewed_at)
		VALUES ($1,$2,$3,now())`, ids.New("tlv"), link.ID, link.TenantID)
	return err
}

const analyticsHonesty = "Opens are page loads, not unique customers."

func (s *Service) TenantAnalytics(ctx context.Context, tenantID string, days int) (trackinglinks.TenantAnalytics, error) {
	if days != 30 {
		days = 7
	}
	now := time.Now().UTC()
	since := now.AddDate(0, 0, -days)
	out := trackinglinks.TenantAnalytics{
		Days:    days,
		AsOf:    now,
		TopJobs: make([]trackinglinks.TenantAnalyticsJob, 0),
		Honesty: analyticsHonesty,
	}
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(DISTINCT link_id)
		FROM tracking_link_views
		WHERE tenant_id=$1 AND viewed_at >= $2`, tenantID, since).Scan(&out.Opens, &out.LinksOpened); err != nil {
		return trackinglinks.TenantAnalytics{}, err
	}
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM tracking_links
		WHERE tenant_id=$1 AND revoked_at IS NULL AND expires_at > now()`, tenantID).Scan(&out.LinksActive); err != nil {
		return trackinglinks.TenantAnalytics{}, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT j.id, j.reference, COUNT(*)::int AS opens
		FROM tracking_link_views v
		JOIN tracking_links tl ON tl.id = v.link_id AND tl.tenant_id = v.tenant_id
		JOIN jobs j ON j.id = tl.job_id AND j.tenant_id = tl.tenant_id
		WHERE v.tenant_id=$1 AND v.viewed_at >= $2
		GROUP BY j.id, j.reference
		ORDER BY opens DESC, j.reference ASC
		LIMIT 10`, tenantID, since)
	if err != nil {
		return trackinglinks.TenantAnalytics{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var row trackinglinks.TenantAnalyticsJob
		if err := rows.Scan(&row.JobID, &row.Reference, &row.Opens); err != nil {
			return trackinglinks.TenantAnalytics{}, err
		}
		out.TopJobs = append(out.TopJobs, row)
	}
	return out, rows.Err()
}

func (s *Service) JobAnalytics(ctx context.Context, tenantID, jobID string) (trackinglinks.JobAnalytics, error) {
	var exists bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM jobs WHERE id=$1 AND tenant_id=$2)`, jobID, tenantID).Scan(&exists); err != nil {
		return trackinglinks.JobAnalytics{}, err
	}
	if !exists {
		return trackinglinks.JobAnalytics{}, apperr.NotFound("job")
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT tl.id, tl.label, tl.created_at, tl.expires_at, tl.revoked_at,
		       COALESCE(v.opens, 0)::int, v.last_viewed_at
		FROM tracking_links tl
		LEFT JOIN (
			SELECT link_id, COUNT(*)::int AS opens, MAX(viewed_at) AS last_viewed_at
			FROM tracking_link_views
			WHERE tenant_id=$1
			GROUP BY link_id
		) v ON v.link_id = tl.id
		WHERE tl.tenant_id=$1 AND tl.job_id=$2
		ORDER BY tl.created_at DESC`, tenantID, jobID)
	if err != nil {
		return trackinglinks.JobAnalytics{}, err
	}
	defer rows.Close()
	out := trackinglinks.JobAnalytics{JobID: jobID, Links: make([]trackinglinks.JobAnalyticsLink, 0)}
	for rows.Next() {
		var l trackinglinks.JobAnalyticsLink
		var revoked sql.NullTime
		var last sql.NullTime
		if err := rows.Scan(&l.LinkID, &l.Label, &l.CreatedAt, &l.ExpiresAt, &revoked, &l.Opens, &last); err != nil {
			return trackinglinks.JobAnalytics{}, err
		}
		if revoked.Valid {
			t := revoked.Time.UTC()
			l.RevokedAt = &t
		}
		if last.Valid {
			t := last.Time.UTC()
			l.LastViewedAt = &t
		}
		l.CreatedAt = l.CreatedAt.UTC()
		l.ExpiresAt = l.ExpiresAt.UTC()
		out.Links = append(out.Links, l)
	}
	return out, rows.Err()
}

func publicNotFound() error {
	return apperr.NotFound("tracking link")
}

func truncateToken(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 128 {
		return s[:128]
	}
	return s
}
