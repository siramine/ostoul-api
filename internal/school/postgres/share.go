package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func (s *Service) CreateShareLink(ctx context.Context, tenantID, studentID, actorID string, in school.CreateShareLinkInput) (school.ShareLink, error) {
	st, err := s.loadStudent(ctx, tenantID, studentID)
	if err != nil {
		return school.ShareLink{}, err
	}
	guardianID := strings.TrimSpace(in.GuardianID)
	if guardianID != "" {
		if _, err := s.loadGuardian(ctx, tenantID, guardianID); err != nil {
			return school.ShareLink{}, err
		}
	}
	now := time.Now().UTC()
	hours := in.VisibilityHours
	if hours <= 0 {
		hours = school.ShareDefaultVisibilityHours
	}
	if hours > school.ShareMaxVisibilityHours {
		hours = school.ShareMaxVisibilityHours
	}
	expires := now.Add(time.Duration(hours) * time.Hour)
	if in.ExpiresAt != nil && !in.ExpiresAt.IsZero() {
		expires = in.ExpiresAt.UTC()
	}
	if !expires.After(now) {
		return school.ShareLink{}, apperr.Validation("expiresAt must be in the future", apperr.FieldIssue{Field: "expiresAt", Issue: "invalid"})
	}
	precision := in.PrecisionM
	if precision <= 0 {
		if settings, serr := s.GetSettings(ctx, tenantID); serr == nil && settings.PrecisionM > 0 {
			precision = settings.PrecisionM
		} else {
			precision = school.ShareDefaultPrecisionM
		}
	}
	if precision < trackinglinks.MinPrecisionM {
		precision = trackinglinks.MinPrecisionM
	}
	if precision > trackinglinks.MaxPrecisionM {
		precision = trackinglinks.MaxPrecisionM
	}
	raw, err := trackinglinks.NewRawToken()
	if err != nil {
		return school.ShareLink{}, apperr.Internal("token generation failed", err)
	}
	link := school.ShareLink{
		ID: ids.New("ssl"), TenantID: tenantID, StudentID: st.ID, GuardianID: guardianID,
		Label: strings.TrimSpace(in.Label), PrecisionM: precision, ExpiresAt: expires,
		CreatedBy: actorID, CreatedAt: now, UpdatedAt: now,
		Token: raw, URLPath: "/api/v1/public/school/share/" + raw,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO school_share_links (
			id, tenant_id, student_id, guardian_id, token_hash, label, precision_m,
			expires_at, created_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)`,
		link.ID, tenantID, link.StudentID, link.GuardianID, trackinglinks.HashToken(raw),
		link.Label, link.PrecisionM, link.ExpiresAt, actorID, now,
	)
	if err != nil {
		return school.ShareLink{}, err
	}
	return link, nil
}

func (s *Service) ListShareLinks(ctx context.Context, tenantID, studentID string) ([]school.ShareLink, error) {
	if _, err := s.loadStudent(ctx, tenantID, studentID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, student_id, guardian_id, label, precision_m, expires_at,
		       revoked_at, last_viewed_at, created_by, created_at, updated_at
		FROM school_share_links
		WHERE tenant_id=$1 AND student_id=$2
		ORDER BY created_at DESC`, tenantID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.ShareLink, 0)
	for rows.Next() {
		var l school.ShareLink
		if err := rows.Scan(
			&l.ID, &l.TenantID, &l.StudentID, &l.GuardianID, &l.Label, &l.PrecisionM, &l.ExpiresAt,
			&l.RevokedAt, &l.LastViewedAt, &l.CreatedBy, &l.CreatedAt, &l.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) RevokeShareLink(ctx context.Context, tenantID, linkID string) (school.ShareLink, error) {
	now := time.Now().UTC()
	row := s.Pool.QueryRow(ctx, `
		UPDATE school_share_links SET revoked_at=$3, updated_at=$3
		WHERE id=$1 AND tenant_id=$2 AND revoked_at IS NULL
		RETURNING id, tenant_id, student_id, guardian_id, label, precision_m, expires_at,
		          revoked_at, last_viewed_at, created_by, created_at, updated_at`,
		linkID, tenantID, now)
	var l school.ShareLink
	err := row.Scan(
		&l.ID, &l.TenantID, &l.StudentID, &l.GuardianID, &l.Label, &l.PrecisionM, &l.ExpiresAt,
		&l.RevokedAt, &l.LastViewedAt, &l.CreatedBy, &l.CreatedAt, &l.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.ShareLink{}, apperr.NotFound("school share link")
	}
	if err != nil {
		return school.ShareLink{}, err
	}
	return l, nil
}

func (s *Service) PublicShareView(ctx context.Context, rawToken string) (school.SharePublicView, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return school.SharePublicView{}, apperr.NotFound("school share link")
	}
	now := time.Now().UTC()
	var (
		tenantID, studentID string
		precision           int
		expires             time.Time
		revoked             *time.Time
		linkID              string
	)
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, student_id, precision_m, expires_at, revoked_at
		FROM school_share_links WHERE token_hash=$1`, trackinglinks.HashToken(rawToken)).
		Scan(&linkID, &tenantID, &studentID, &precision, &expires, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.SharePublicView{}, apperr.NotFound("school share link")
	}
	if err != nil {
		return school.SharePublicView{}, err
	}
	if revoked != nil || !expires.After(now) {
		return school.SharePublicView{}, apperr.NotFound("school share link")
	}
	st, err := s.loadStudent(ctx, tenantID, studentID)
	if err != nil {
		return school.SharePublicView{}, apperr.NotFound("school share link")
	}
	live, err := s.buildStudentLive(ctx, tenantID, studentID, precision)
	if err != nil {
		return school.SharePublicView{}, err
	}
	_, _ = s.Pool.Exec(ctx, `UPDATE school_share_links SET last_viewed_at=$2, updated_at=$2 WHERE id=$1`, linkID, now)
	return school.SharePublicView{
		StudentDisplayName: school.DisplayName(st.FirstName, st.LastName),
		ExpiresAt:          expires,
		Live:               live,
	}, nil
}

// buildStudentLive is parent-live without guardian membership check (share + internal).
func (s *Service) buildStudentLive(ctx context.Context, tenantID, studentID string, precision int) (school.ParentLive, error) {
	if precision <= 0 {
		settings, err := s.GetSettings(ctx, tenantID)
		if err != nil {
			return school.ParentLive{}, err
		}
		precision = settings.PrecisionM
	}
	if precision <= 0 {
		precision = school.DefaultPrecisionM
	}
	if precision < trackinglinks.MinPrecisionM {
		precision = trackinglinks.MinPrecisionM
	}
	if precision > trackinglinks.MaxPrecisionM {
		precision = trackinglinks.MaxPrecisionM
	}

	out := school.ParentLive{StudentID: studentID, Attendance: &school.ParentAttendanceSnap{Status: "waiting"}}
	stop, err := s.findStudentStop(ctx, tenantID, studentID)
	if err != nil {
		return school.ParentLive{}, err
	}
	if stop != nil {
		out.Target = &school.ParentStop{
			ID: stop.ID, Name: stop.Name, Kind: "stop", Lat: stop.Lat, Lng: stop.Lng, Seq: stop.Seq,
		}
	}
	_, dateStr, err := parseRunDate("")
	if err != nil {
		return school.ParentLive{}, err
	}
	routeID := ""
	if stop != nil {
		routeID = stop.RouteID
	}
	run, err := s.findRunForStudentDate(ctx, tenantID, studentID, dateStr, routeID)
	if err != nil {
		return school.ParentLive{}, err
	}
	if run != nil {
		out.RunID = run.ID
		out.RunStatus = run.Status
		snap := s.latestAttendanceSnap(ctx, tenantID, run.ID, studentID)
		out.Attendance = &snap
		if run.VehicleID != "" && s.Positions != nil {
			pos, perr := s.Positions.LatestForVehicle(ctx, tenantID, run.VehicleID)
			if perr == nil {
				slat, slng := trackinglinks.SnapCoordinate(pos.Lat, pos.Lng, precision)
				updated := pos.RecordedAt
				if updated.IsZero() {
					updated = pos.ReceivedAt
				}
				out.Vehicle = &school.ParentLiveVehicle{
					Lat: slat, Lng: slng, UpdatedAt: updated, PrecisionM: precision,
				}
				if out.Target != nil && out.Target.Lat != nil && out.Target.Lng != nil {
					dist := school.HaversineM(slat, slng, *out.Target.Lat, *out.Target.Lng)
					out.DistanceM = &dist
					speed := pos.SpeedKmh
					if speed < 5 {
						speed = 20
					}
					etaSec := dist / (speed * 1000.0 / 3600.0)
					eta := time.Now().UTC().Add(time.Duration(etaSec) * time.Second)
					out.EtaAt = &eta
				}
			}
		}
	}
	return out, nil
}
