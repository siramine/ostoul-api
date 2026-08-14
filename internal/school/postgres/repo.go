package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/drivers"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type Service struct {
	Pool     *pgxpool.Pool
	Vehicles vehicles.Service
	Drivers  drivers.Service
	Bus      eventbus.Bus
	Alerts   *alertspg.AlertRepo
	// S3 parent live: vehicle_current_state reader (optional in unit tests)
	Positions PositionReader
	// Routing is optional OSRM client for parent live road ETA (nil = haversine).
	Routing routing.Client
	// S2b mobile platform deps (optional in unit tests)
	Mail       auth.Mailer
	JWT        *auth.JWTManager
	Refresh    auth.RefreshStore
	RefreshTTL time.Duration
	WebBase    string
	Billing    billingGate
}

// PositionReader reads latest vehicle position for parent live (VCS).
type PositionReader interface {
	LatestForVehicle(ctx context.Context, tenantID, vehicleID string) (telemetry.Position, error)
}

// billingGate checks school_transport for parent magic-link verify.
type billingGate interface {
	Require(ctx context.Context, tenantID, entitlement string) error
}

func clamp(n int) int {
	if n <= 0 {
		return 200
	}
	if n > 500 {
		return 500
	}
	return n
}

func (s *Service) CreateStudent(ctx context.Context, tenantID string, in school.CreateStudentInput) (school.Student, error) {
	first := strings.TrimSpace(in.FirstName)
	last := strings.TrimSpace(in.LastName)
	if first == "" {
		return school.Student{}, apperr.Validation("firstName required", apperr.FieldIssue{Field: "firstName", Issue: "required"})
	}
	if last == "" {
		return school.Student{}, apperr.Validation("lastName required", apperr.FieldIssue{Field: "lastName", Issue: "required"})
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = school.StudentActive
	}
	if status != school.StudentActive && status != school.StudentInactive {
		return school.Student{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
	}
	now := time.Now().UTC()
	st := school.Student{
		ID: ids.New("sst"), TenantID: tenantID, FirstName: first, LastName: last,
		ExternalRef: strings.TrimSpace(in.ExternalRef), Grade: strings.TrimSpace(in.Grade),
		ClassName: strings.TrimSpace(in.ClassName), Status: status,
		MedicalNotes: strings.TrimSpace(in.MedicalNotes), Notes: strings.TrimSpace(in.Notes),
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO school_students (
			id, tenant_id, first_name, last_name, external_ref, grade, class_name, status,
			medical_notes, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		st.ID, tenantID, st.FirstName, st.LastName, st.ExternalRef, st.Grade, st.ClassName, st.Status,
		st.MedicalNotes, st.Notes, now, now,
	)
	return st, err
}

func (s *Service) GetStudent(ctx context.Context, tenantID, id string) (school.Student, error) {
	return s.loadStudent(ctx, tenantID, id)
}

func (s *Service) ListStudents(ctx context.Context, tenantID string, f school.StudentListFilter) ([]school.Student, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, first_name, last_name, external_ref, grade, class_name, status,
		medical_notes, notes, created_at, updated_at FROM school_students WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if qstr := strings.TrimSpace(f.Q); qstr != "" {
		q += fmt.Sprintf(` AND (first_name ILIKE $%d OR last_name ILIKE $%d OR external_ref ILIKE $%d OR class_name ILIKE $%d)`, n, n, n, n)
		args = append(args, "%"+qstr+"%")
		n++
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, st)
		n++
	}
	q += fmt.Sprintf(` ORDER BY last_name ASC, first_name ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.Student, 0)
	for rows.Next() {
		st, err := scanStudent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) PatchStudent(ctx context.Context, tenantID, id string, in school.PatchStudentInput) (school.Student, error) {
	st, err := s.loadStudent(ctx, tenantID, id)
	if err != nil {
		return school.Student{}, err
	}
	if in.FirstName != nil {
		v := strings.TrimSpace(*in.FirstName)
		if v == "" {
			return school.Student{}, apperr.Validation("firstName required", apperr.FieldIssue{Field: "firstName", Issue: "required"})
		}
		st.FirstName = v
	}
	if in.LastName != nil {
		v := strings.TrimSpace(*in.LastName)
		if v == "" {
			return school.Student{}, apperr.Validation("lastName required", apperr.FieldIssue{Field: "lastName", Issue: "required"})
		}
		st.LastName = v
	}
	if in.ExternalRef != nil {
		st.ExternalRef = strings.TrimSpace(*in.ExternalRef)
	}
	if in.Grade != nil {
		st.Grade = strings.TrimSpace(*in.Grade)
	}
	if in.ClassName != nil {
		st.ClassName = strings.TrimSpace(*in.ClassName)
	}
	if in.Status != nil {
		v := strings.TrimSpace(*in.Status)
		if v != school.StudentActive && v != school.StudentInactive {
			return school.Student{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
		}
		st.Status = v
	}
	if in.MedicalNotes != nil {
		st.MedicalNotes = strings.TrimSpace(*in.MedicalNotes)
	}
	if in.Notes != nil {
		st.Notes = strings.TrimSpace(*in.Notes)
	}
	st.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_students SET first_name=$1, last_name=$2, external_ref=$3, grade=$4, class_name=$5,
			status=$6, medical_notes=$7, notes=$8, updated_at=$9 WHERE id=$10 AND tenant_id=$11`,
		st.FirstName, st.LastName, st.ExternalRef, st.Grade, st.ClassName, st.Status, st.MedicalNotes, st.Notes,
		st.UpdatedAt, id, tenantID,
	)
	return st, err
}

func (s *Service) CreateGuardian(ctx context.Context, tenantID string, in school.CreateGuardianInput) (school.Guardian, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return school.Guardian{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	notifyEmail, notifySMS, notifyPush := true, false, true
	if in.NotifyEmail != nil {
		notifyEmail = *in.NotifyEmail
	}
	if in.NotifySMS != nil {
		notifySMS = *in.NotifySMS
	}
	if in.NotifyPush != nil {
		notifyPush = *in.NotifyPush
	}
	now := time.Now().UTC()
	g := school.Guardian{
		ID: ids.New("sgu"), TenantID: tenantID, Name: name,
		Email: strings.TrimSpace(in.Email), Phone: strings.TrimSpace(in.Phone),
		NotifyEmail: notifyEmail, NotifySMS: notifySMS, NotifyPush: notifyPush,
		NotifyBoarded: true, NotifyArrival: true, NotifyMissed: true,
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO school_guardians (
			id, tenant_id, name, email, phone, notify_email, notify_sms, notify_push,
			notify_boarded, notify_arrival, notify_missed, quiet_hours_start, quiet_hours_end,
			notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		g.ID, tenantID, g.Name, g.Email, g.Phone, g.NotifyEmail, g.NotifySMS, g.NotifyPush,
		g.NotifyBoarded, g.NotifyArrival, g.NotifyMissed, g.QuietHoursStart, g.QuietHoursEnd,
		g.Notes, now, now,
	)
	return g, err
}

func (s *Service) GetGuardian(ctx context.Context, tenantID, id string) (school.Guardian, error) {
	return s.loadGuardian(ctx, tenantID, id)
}

func (s *Service) ListGuardians(ctx context.Context, tenantID string, f school.GuardianListFilter) ([]school.Guardian, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, name, email, phone, notify_email, notify_sms, notify_push,
			notify_boarded, notify_arrival, notify_missed, quiet_hours_start, quiet_hours_end,
			notes, last_invited_at, created_at, updated_at
		FROM school_guardians WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if qstr := strings.TrimSpace(f.Q); qstr != "" {
		q += fmt.Sprintf(` AND (name ILIKE $%d OR email ILIKE $%d OR phone ILIKE $%d)`, n, n, n)
		args = append(args, "%"+qstr+"%")
		n++
	}
	q += fmt.Sprintf(` ORDER BY name ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.Guardian, 0)
	for rows.Next() {
		g, err := scanGuardian(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Service) PatchGuardian(ctx context.Context, tenantID, id string, in school.PatchGuardianInput) (school.Guardian, error) {
	g, err := s.loadGuardian(ctx, tenantID, id)
	if err != nil {
		return school.Guardian{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return school.Guardian{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		g.Name = v
	}
	if in.Email != nil {
		g.Email = strings.TrimSpace(*in.Email)
	}
	if in.Phone != nil {
		g.Phone = strings.TrimSpace(*in.Phone)
	}
	if in.NotifyEmail != nil {
		g.NotifyEmail = *in.NotifyEmail
	}
	if in.NotifySMS != nil {
		g.NotifySMS = *in.NotifySMS
	}
	if in.NotifyPush != nil {
		g.NotifyPush = *in.NotifyPush
	}
	if in.Notes != nil {
		g.Notes = strings.TrimSpace(*in.Notes)
	}
	g.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_guardians SET name=$1, email=$2, phone=$3, notify_email=$4, notify_sms=$5, notify_push=$6,
			notify_boarded=$7, notify_arrival=$8, notify_missed=$9, quiet_hours_start=$10, quiet_hours_end=$11,
			notes=$12, updated_at=$13 WHERE id=$14 AND tenant_id=$15`,
		g.Name, g.Email, g.Phone, g.NotifyEmail, g.NotifySMS, g.NotifyPush,
		g.NotifyBoarded, g.NotifyArrival, g.NotifyMissed, g.QuietHoursStart, g.QuietHoursEnd,
		g.Notes, g.UpdatedAt, id, tenantID,
	)
	return g, err
}

func (s *Service) LinkGuardian(ctx context.Context, tenantID, studentID string, in school.LinkGuardianInput) (school.GuardianLink, error) {
	if _, err := s.loadStudent(ctx, tenantID, studentID); err != nil {
		return school.GuardianLink{}, err
	}
	guardianID := strings.TrimSpace(in.GuardianID)
	if guardianID == "" {
		return school.GuardianLink{}, apperr.Validation("guardianId required", apperr.FieldIssue{Field: "guardianId", Issue: "required"})
	}
	if _, err := s.loadGuardian(ctx, tenantID, guardianID); err != nil {
		return school.GuardianLink{}, err
	}
	rel := strings.TrimSpace(in.Relationship)
	if rel == "" {
		rel = "guardian"
	}
	now := time.Now().UTC()
	link := school.GuardianLink{
		ID: ids.New("sgl"), TenantID: tenantID, StudentID: studentID, GuardianID: guardianID,
		Relationship: rel, PrimaryContact: in.PrimaryContact, CreatedAt: now,
	}
	row := s.Pool.QueryRow(ctx, `
		INSERT INTO school_guardian_links (id, tenant_id, student_id, guardian_id, relationship, primary_contact, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (student_id, guardian_id) DO UPDATE SET
			relationship = EXCLUDED.relationship,
			primary_contact = EXCLUDED.primary_contact
		RETURNING id, tenant_id, student_id, guardian_id, relationship, primary_contact, created_at`,
		link.ID, tenantID, studentID, guardianID, rel, in.PrimaryContact, now,
	)
	return scanLink(row)
}

func (s *Service) UnlinkGuardian(ctx context.Context, tenantID, studentID, guardianID string) error {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM school_guardian_links WHERE tenant_id=$1 AND student_id=$2 AND guardian_id=$3`,
		tenantID, studentID, guardianID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("school guardian link")
	}
	return nil
}

func (s *Service) ListStudentGuardians(ctx context.Context, tenantID, studentID string) ([]school.GuardianLink, error) {
	if _, err := s.loadStudent(ctx, tenantID, studentID); err != nil {
		return nil, err
	}
	return s.listLinks(ctx, tenantID, `student_id`, studentID)
}

func (s *Service) ListGuardianStudents(ctx context.Context, tenantID, guardianID string) ([]school.GuardianLink, error) {
	if _, err := s.loadGuardian(ctx, tenantID, guardianID); err != nil {
		return nil, err
	}
	return s.listLinks(ctx, tenantID, `guardian_id`, guardianID)
}

func (s *Service) listLinks(ctx context.Context, tenantID, col, id string) ([]school.GuardianLink, error) {
	q := fmt.Sprintf(`SELECT id, tenant_id, student_id, guardian_id, relationship, primary_contact, created_at
		FROM school_guardian_links WHERE tenant_id=$1 AND %s=$2 ORDER BY created_at ASC`, col)
	rows, err := s.Pool.Query(ctx, q, tenantID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.GuardianLink, 0)
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) CreateRoute(ctx context.Context, tenantID string, in school.CreateRouteInput) (school.Route, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return school.Route{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	dir := strings.TrimSpace(in.Direction)
	if dir == "" {
		dir = "outbound"
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := time.Now().UTC()
	rt := school.Route{
		ID: ids.New("srt"), TenantID: tenantID, Name: name, Code: strings.TrimSpace(in.Code),
		Direction: dir, Active: active, Notes: strings.TrimSpace(in.Notes),
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO school_routes (id, tenant_id, name, code, direction, active, notes, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		rt.ID, tenantID, rt.Name, rt.Code, rt.Direction, rt.Active, rt.Notes, now, now,
	)
	return rt, err
}

func (s *Service) GetRoute(ctx context.Context, tenantID, id string) (school.Route, error) {
	return s.loadRoute(ctx, tenantID, id)
}

func (s *Service) ListRoutes(ctx context.Context, tenantID string, f school.RouteListFilter) ([]school.Route, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, name, code, direction, active, notes, created_at, updated_at
		FROM school_routes WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.Active != nil {
		q += fmt.Sprintf(` AND active=$%d`, n)
		args = append(args, *f.Active)
		n++
	}
	q += fmt.Sprintf(` ORDER BY name ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.Route, 0)
	for rows.Next() {
		rt, err := scanRoute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (s *Service) PatchRoute(ctx context.Context, tenantID, id string, in school.PatchRouteInput) (school.Route, error) {
	rt, err := s.loadRoute(ctx, tenantID, id)
	if err != nil {
		return school.Route{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return school.Route{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		rt.Name = v
	}
	if in.Code != nil {
		rt.Code = strings.TrimSpace(*in.Code)
	}
	if in.Direction != nil {
		rt.Direction = strings.TrimSpace(*in.Direction)
	}
	if in.Active != nil {
		rt.Active = *in.Active
	}
	if in.Notes != nil {
		rt.Notes = strings.TrimSpace(*in.Notes)
	}
	rt.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_routes SET name=$1, code=$2, direction=$3, active=$4, notes=$5, updated_at=$6
		WHERE id=$7 AND tenant_id=$8`,
		rt.Name, rt.Code, rt.Direction, rt.Active, rt.Notes, rt.UpdatedAt, id, tenantID,
	)
	return rt, err
}

func (s *Service) CreateStop(ctx context.Context, tenantID, routeID string, in school.CreateStopInput) (school.Stop, error) {
	if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
		return school.Stop{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return school.Stop{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	seq := 0
	if in.Seq != nil {
		seq = *in.Seq
	} else {
		var maxSeq *int
		_ = s.Pool.QueryRow(ctx, `
			SELECT MAX(seq) FROM school_stops WHERE tenant_id=$1 AND route_id=$2`, tenantID, routeID,
		).Scan(&maxSeq)
		if maxSeq != nil {
			seq = *maxSeq + 1
		}
	}
	radius := 50
	if in.RadiusM != nil && *in.RadiusM > 0 {
		radius = *in.RadiusM
	}
	now := time.Now().UTC()
	st := school.Stop{
		ID: ids.New("ssp"), TenantID: tenantID, RouteID: routeID, Seq: seq, Name: name,
		SiteID: strings.TrimSpace(in.SiteID), Lat: in.Lat, Lng: in.Lng,
		WindowStart: strings.TrimSpace(in.WindowStart), WindowEnd: strings.TrimSpace(in.WindowEnd),
		GeofenceID: strings.TrimSpace(in.GeofenceID), RadiusM: radius, Notes: strings.TrimSpace(in.Notes),
		CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO school_stops (
			id, tenant_id, route_id, seq, name, site_id, lat, lng, window_start, window_end,
			geofence_id, radius_m, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		st.ID, tenantID, routeID, st.Seq, st.Name, st.SiteID, st.Lat, st.Lng, st.WindowStart, st.WindowEnd,
		st.GeofenceID, st.RadiusM, st.Notes, now, now,
	)
	return st, err
}

func (s *Service) GetStop(ctx context.Context, tenantID, stopID string) (school.Stop, error) {
	return s.loadStop(ctx, tenantID, stopID)
}

func (s *Service) PatchStop(ctx context.Context, tenantID, stopID string, in school.PatchStopInput) (school.Stop, error) {
	st, err := s.loadStop(ctx, tenantID, stopID)
	if err != nil {
		return school.Stop{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return school.Stop{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		st.Name = v
	}
	if in.SiteID != nil {
		st.SiteID = strings.TrimSpace(*in.SiteID)
	}
	if in.Lat != nil {
		st.Lat = in.Lat
	}
	if in.Lng != nil {
		st.Lng = in.Lng
	}
	if in.WindowStart != nil {
		st.WindowStart = strings.TrimSpace(*in.WindowStart)
	}
	if in.WindowEnd != nil {
		st.WindowEnd = strings.TrimSpace(*in.WindowEnd)
	}
	if in.GeofenceID != nil {
		st.GeofenceID = strings.TrimSpace(*in.GeofenceID)
	}
	if in.RadiusM != nil && *in.RadiusM > 0 {
		st.RadiusM = *in.RadiusM
	}
	if in.Notes != nil {
		st.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Seq != nil {
		st.Seq = *in.Seq
	}
	st.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_stops SET seq=$1, name=$2, site_id=$3, lat=$4, lng=$5, window_start=$6, window_end=$7,
			geofence_id=$8, radius_m=$9, notes=$10, updated_at=$11
		WHERE id=$12 AND tenant_id=$13`,
		st.Seq, st.Name, st.SiteID, st.Lat, st.Lng, st.WindowStart, st.WindowEnd,
		st.GeofenceID, st.RadiusM, st.Notes, st.UpdatedAt, stopID, tenantID,
	)
	return st, err
}

func (s *Service) DeleteStop(ctx context.Context, tenantID, stopID string) error {
	st, err := s.loadStop(ctx, tenantID, stopID)
	if err != nil {
		return err
	}
	var runRefs int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM school_run_stops WHERE tenant_id=$1 AND stop_id=$2`, tenantID, stopID,
	).Scan(&runRefs); err != nil {
		return err
	}
	if runRefs > 0 {
		return apperr.Conflict("stop is referenced by run history and cannot be deleted")
	}
	var attRefs int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM school_attendance WHERE tenant_id=$1 AND stop_id=$2`, tenantID, stopID,
	).Scan(&attRefs); err != nil {
		return err
	}
	if attRefs > 0 {
		return apperr.Conflict("stop is referenced by attendance and cannot be deleted")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		DELETE FROM school_stops WHERE id=$1 AND tenant_id=$2`, stopID, tenantID); err != nil {
		return err
	}
	// Compact seq for remaining stops on the route.
	rows, err := tx.Query(ctx, `
		SELECT id FROM school_stops WHERE tenant_id=$1 AND route_id=$2 ORDER BY seq ASC, name ASC`,
		tenantID, st.RouteID,
	)
	if err != nil {
		return err
	}
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `
			UPDATE school_stops SET seq=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
			i, now, id, tenantID,
		); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) ListStops(ctx context.Context, tenantID, routeID string) ([]school.Stop, error) {
	if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, route_id, seq, name, site_id, lat, lng, window_start, window_end,
			geofence_id, radius_m, notes, created_at, updated_at
		FROM school_stops WHERE tenant_id=$1 AND route_id=$2 ORDER BY seq ASC, name ASC`,
		tenantID, routeID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.Stop, 0)
	for rows.Next() {
		st, err := scanStop(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) ReorderStops(ctx context.Context, tenantID, routeID string, in school.ReorderStopsInput) ([]school.Stop, error) {
	if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
		return nil, err
	}
	if len(in.StopIDs) == 0 {
		return nil, apperr.Validation("stopIds required", apperr.FieldIssue{Field: "stopIds", Issue: "required"})
	}
	existing, err := s.ListStops(ctx, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]school.Stop, len(existing))
	for _, st := range existing {
		byID[st.ID] = st
	}
	if len(in.StopIDs) != len(existing) {
		return nil, apperr.Validation("stopIds must include every stop on the route", apperr.FieldIssue{Field: "stopIds", Issue: "incomplete"})
	}
	seen := map[string]struct{}{}
	for _, id := range in.StopIDs {
		if _, ok := byID[id]; !ok {
			return nil, apperr.Validation("unknown stopId", apperr.FieldIssue{Field: "stopIds", Issue: "invalid"})
		}
		if _, dup := seen[id]; dup {
			return nil, apperr.Validation("duplicate stopId", apperr.FieldIssue{Field: "stopIds", Issue: "duplicate"})
		}
		seen[id] = struct{}{}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	now := time.Now().UTC()
	for i, id := range in.StopIDs {
		if _, err := tx.Exec(ctx, `
			UPDATE school_stops SET seq=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4 AND route_id=$5`,
			i, now, id, tenantID, routeID,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.ListStops(ctx, tenantID, routeID)
}

func (s *Service) SetStopPassengers(ctx context.Context, tenantID, stopID string, in school.SetPassengersInput) ([]string, error) {
	stop, err := s.loadStop(ctx, tenantID, stopID)
	if err != nil {
		return nil, err
	}
	_ = stop
	unique := make([]string, 0, len(in.StudentIDs))
	seen := map[string]struct{}{}
	for _, raw := range in.StudentIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		if _, err := s.loadStudent(ctx, tenantID, id); err != nil {
			return nil, err
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM school_stop_passengers WHERE tenant_id=$1 AND stop_id=$2`, tenantID, stopID); err != nil {
		return nil, err
	}
	for _, sid := range unique {
		if _, err := tx.Exec(ctx, `
			INSERT INTO school_stop_passengers (stop_id, tenant_id, student_id) VALUES ($1,$2,$3)`,
			stopID, tenantID, sid,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return unique, nil
}

func (s *Service) ListStopPassengers(ctx context.Context, tenantID, stopID string) ([]string, error) {
	if _, err := s.loadStop(ctx, tenantID, stopID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT student_id FROM school_stop_passengers WHERE tenant_id=$1 AND stop_id=$2 ORDER BY student_id`,
		tenantID, stopID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Service) CreateAssignment(ctx context.Context, tenantID string, in school.CreateAssignmentInput) (school.Assignment, error) {
	routeID := strings.TrimSpace(in.RouteID)
	if routeID == "" {
		return school.Assignment{}, apperr.Validation("routeId required", apperr.FieldIssue{Field: "routeId", Issue: "required"})
	}
	if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
		return school.Assignment{}, err
	}
	vehicleID := strings.TrimSpace(in.VehicleID)
	driverID := strings.TrimSpace(in.DriverID)
	if err := s.validateVehicleDriver(ctx, tenantID, vehicleID, driverID); err != nil {
		return school.Assignment{}, err
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = school.AssignmentActive
	}
	if status != school.AssignmentActive && status != school.AssignmentInactive {
		return school.Assignment{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
	}
	now := time.Now().UTC()
	a := school.Assignment{
		ID: ids.New("sra"), TenantID: tenantID, RouteID: routeID,
		VehicleID: vehicleID, DriverID: driverID, Status: status,
		EffectiveFrom: dateOnly(in.EffectiveFrom), EffectiveTo: dateOnly(in.EffectiveTo),
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO school_route_assignments (
			id, tenant_id, route_id, vehicle_id, driver_id, status, effective_from, effective_to, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		a.ID, tenantID, a.RouteID, a.VehicleID, a.DriverID, a.Status, a.EffectiveFrom, a.EffectiveTo, a.Notes, now, now,
	)
	return a, err
}

func (s *Service) GetAssignment(ctx context.Context, tenantID, id string) (school.Assignment, error) {
	return s.loadAssignment(ctx, tenantID, id)
}

func (s *Service) ListAssignments(ctx context.Context, tenantID string, f school.AssignmentListFilter) ([]school.Assignment, error) {
	limit := clamp(f.Limit)
	q := `SELECT id, tenant_id, route_id, vehicle_id, driver_id, status, effective_from, effective_to, notes, created_at, updated_at
		FROM school_route_assignments WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if st := strings.TrimSpace(f.Status); st != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, st)
		n++
	}
	if rid := strings.TrimSpace(f.RouteID); rid != "" {
		q += fmt.Sprintf(` AND route_id=$%d`, n)
		args = append(args, rid)
		n++
	}
	if vid := strings.TrimSpace(f.VehicleID); vid != "" {
		q += fmt.Sprintf(` AND vehicle_id=$%d`, n)
		args = append(args, vid)
		n++
	}
	if did := strings.TrimSpace(f.DriverID); did != "" {
		q += fmt.Sprintf(` AND driver_id=$%d`, n)
		args = append(args, did)
		n++
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.Assignment, 0)
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) PatchAssignment(ctx context.Context, tenantID, id string, in school.PatchAssignmentInput) (school.Assignment, error) {
	a, err := s.loadAssignment(ctx, tenantID, id)
	if err != nil {
		return school.Assignment{}, err
	}
	if in.RouteID != nil {
		rid := strings.TrimSpace(*in.RouteID)
		if rid == "" {
			return school.Assignment{}, apperr.Validation("routeId required", apperr.FieldIssue{Field: "routeId", Issue: "required"})
		}
		if _, err := s.loadRoute(ctx, tenantID, rid); err != nil {
			return school.Assignment{}, err
		}
		a.RouteID = rid
	}
	if in.VehicleID != nil {
		a.VehicleID = strings.TrimSpace(*in.VehicleID)
	}
	if in.DriverID != nil {
		a.DriverID = strings.TrimSpace(*in.DriverID)
	}
	if err := s.validateVehicleDriver(ctx, tenantID, a.VehicleID, a.DriverID); err != nil {
		return school.Assignment{}, err
	}
	if in.Status != nil {
		v := strings.TrimSpace(*in.Status)
		if v != school.AssignmentActive && v != school.AssignmentInactive {
			return school.Assignment{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
		}
		a.Status = v
	}
	if in.ClearFrom {
		a.EffectiveFrom = nil
	} else if in.EffectiveFrom != nil {
		a.EffectiveFrom = dateOnly(in.EffectiveFrom)
	}
	if in.ClearTo {
		a.EffectiveTo = nil
	} else if in.EffectiveTo != nil {
		a.EffectiveTo = dateOnly(in.EffectiveTo)
	}
	if in.Notes != nil {
		a.Notes = strings.TrimSpace(*in.Notes)
	}
	a.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_route_assignments SET route_id=$1, vehicle_id=$2, driver_id=$3, status=$4,
			effective_from=$5, effective_to=$6, notes=$7, updated_at=$8 WHERE id=$9 AND tenant_id=$10`,
		a.RouteID, a.VehicleID, a.DriverID, a.Status, a.EffectiveFrom, a.EffectiveTo, a.Notes, a.UpdatedAt, id, tenantID,
	)
	return a, err
}

func (s *Service) GetSettings(ctx context.Context, tenantID string) (school.TenantSettings, error) {
	var st school.TenantSettings
	err := s.Pool.QueryRow(ctx, `
		SELECT tenant_id, position_source, precision_m, share_medical_with_driver, auto_board,
			corridor_radius_m, arrival_imminent_m, notify_parent_on_deviation, updated_at
		FROM school_tenant_settings WHERE tenant_id=$1`, tenantID,
	).Scan(&st.TenantID, &st.PositionSource, &st.PrecisionM, &st.ShareMedicalWithDriver, &st.AutoBoard,
		&st.CorridorRadiusM, &st.ArrivalImminentM, &st.NotifyParentOnDeviation, &st.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.DefaultSettings(tenantID), nil
	}
	return st, err
}

func (s *Service) PatchSettings(ctx context.Context, tenantID string, in school.PatchSettingsInput) (school.TenantSettings, error) {
	st, err := s.GetSettings(ctx, tenantID)
	if err != nil {
		return school.TenantSettings{}, err
	}
	if in.PositionSource != nil {
		src := school.NormalizePositionSource(*in.PositionSource)
		if src == "" {
			return school.TenantSettings{}, apperr.Validation("invalid positionSource", apperr.FieldIssue{Field: "positionSource", Issue: "invalid"})
		}
		st.PositionSource = src
	}
	if in.PrecisionM != nil {
		if *in.PrecisionM < 0 {
			return school.TenantSettings{}, apperr.Validation("precisionM must be >= 0", apperr.FieldIssue{Field: "precisionM", Issue: "invalid"})
		}
		st.PrecisionM = *in.PrecisionM
	}
	if in.ShareMedicalWithDriver != nil {
		st.ShareMedicalWithDriver = *in.ShareMedicalWithDriver
	}
	if in.AutoBoard != nil {
		st.AutoBoard = *in.AutoBoard
	}
	if in.CorridorRadiusM != nil {
		if *in.CorridorRadiusM < 0 {
			return school.TenantSettings{}, apperr.Validation("corridorRadiusM must be >= 0", apperr.FieldIssue{Field: "corridorRadiusM", Issue: "invalid"})
		}
		st.CorridorRadiusM = *in.CorridorRadiusM
	}
	if in.ArrivalImminentM != nil {
		if *in.ArrivalImminentM < 0 {
			return school.TenantSettings{}, apperr.Validation("arrivalImminentM must be >= 0", apperr.FieldIssue{Field: "arrivalImminentM", Issue: "invalid"})
		}
		st.ArrivalImminentM = *in.ArrivalImminentM
	}
	if in.NotifyParentOnDeviation != nil {
		st.NotifyParentOnDeviation = *in.NotifyParentOnDeviation
	}
	if st.CorridorRadiusM <= 0 {
		st.CorridorRadiusM = school.DefaultCorridorRadiusM
	}
	if st.ArrivalImminentM <= 0 {
		st.ArrivalImminentM = school.DefaultArrivalImminentM
	}
	st.TenantID = tenantID
	st.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO school_tenant_settings (
			tenant_id, position_source, precision_m, share_medical_with_driver, auto_board,
			corridor_radius_m, arrival_imminent_m, notify_parent_on_deviation, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (tenant_id) DO UPDATE SET
			position_source = EXCLUDED.position_source,
			precision_m = EXCLUDED.precision_m,
			share_medical_with_driver = EXCLUDED.share_medical_with_driver,
			auto_board = EXCLUDED.auto_board,
			corridor_radius_m = EXCLUDED.corridor_radius_m,
			arrival_imminent_m = EXCLUDED.arrival_imminent_m,
			notify_parent_on_deviation = EXCLUDED.notify_parent_on_deviation,
			updated_at = EXCLUDED.updated_at`,
		tenantID, st.PositionSource, st.PrecisionM, st.ShareMedicalWithDriver, st.AutoBoard,
		st.CorridorRadiusM, st.ArrivalImminentM, st.NotifyParentOnDeviation, st.UpdatedAt,
	)
	return st, err
}

func (s *Service) validateVehicleDriver(ctx context.Context, tenantID, vehicleID, driverID string) error {
	if vehicleID != "" {
		if s.Vehicles != nil {
			if _, err := s.Vehicles.Get(ctx, tenantID, vehicleID); err != nil {
				return err
			}
		} else {
			var exists bool
			err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`, vehicleID, tenantID).Scan(&exists)
			if err != nil {
				return err
			}
			if !exists {
				return apperr.NotFound("vehicle")
			}
		}
	}
	if driverID != "" {
		if s.Drivers != nil {
			if _, err := s.Drivers.Get(ctx, tenantID, driverID); err != nil {
				return err
			}
		} else {
			var exists bool
			err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drivers WHERE id=$1 AND tenant_id=$2)`, driverID, tenantID).Scan(&exists)
			if err != nil {
				return err
			}
			if !exists {
				return apperr.NotFound("driver")
			}
		}
	}
	return nil
}

func dateOnly(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	d := time.Date(t.UTC().Year(), t.UTC().Month(), t.UTC().Day(), 0, 0, 0, 0, time.UTC)
	return &d
}

type scannable interface {
	Scan(dest ...any) error
}

func scanStudent(row scannable) (school.Student, error) {
	var st school.Student
	err := row.Scan(&st.ID, &st.TenantID, &st.FirstName, &st.LastName, &st.ExternalRef, &st.Grade, &st.ClassName,
		&st.Status, &st.MedicalNotes, &st.Notes, &st.CreatedAt, &st.UpdatedAt)
	return st, err
}

func scanGuardian(row scannable) (school.Guardian, error) {
	var g school.Guardian
	err := row.Scan(&g.ID, &g.TenantID, &g.Name, &g.Email, &g.Phone, &g.NotifyEmail, &g.NotifySMS, &g.NotifyPush,
		&g.NotifyBoarded, &g.NotifyArrival, &g.NotifyMissed, &g.QuietHoursStart, &g.QuietHoursEnd,
		&g.Notes, &g.LastInvitedAt, &g.CreatedAt, &g.UpdatedAt)
	return g, err
}

func scanLink(row scannable) (school.GuardianLink, error) {
	var l school.GuardianLink
	err := row.Scan(&l.ID, &l.TenantID, &l.StudentID, &l.GuardianID, &l.Relationship, &l.PrimaryContact, &l.CreatedAt)
	return l, err
}

func scanRoute(row scannable) (school.Route, error) {
	var rt school.Route
	err := row.Scan(&rt.ID, &rt.TenantID, &rt.Name, &rt.Code, &rt.Direction, &rt.Active, &rt.Notes, &rt.CreatedAt, &rt.UpdatedAt)
	return rt, err
}

func scanStop(row scannable) (school.Stop, error) {
	var st school.Stop
	err := row.Scan(&st.ID, &st.TenantID, &st.RouteID, &st.Seq, &st.Name, &st.SiteID, &st.Lat, &st.Lng,
		&st.WindowStart, &st.WindowEnd, &st.GeofenceID, &st.RadiusM, &st.Notes, &st.CreatedAt, &st.UpdatedAt)
	return st, err
}

func scanAssignment(row scannable) (school.Assignment, error) {
	var a school.Assignment
	err := row.Scan(&a.ID, &a.TenantID, &a.RouteID, &a.VehicleID, &a.DriverID, &a.Status,
		&a.EffectiveFrom, &a.EffectiveTo, &a.Notes, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

func (s *Service) loadStudent(ctx context.Context, tenantID, id string) (school.Student, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, first_name, last_name, external_ref, grade, class_name, status,
			medical_notes, notes, created_at, updated_at
		FROM school_students WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	st, err := scanStudent(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Student{}, apperr.NotFound("school student")
	}
	return st, err
}

func (s *Service) loadGuardian(ctx context.Context, tenantID, id string) (school.Guardian, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, email, phone, notify_email, notify_sms, notify_push,
			notify_boarded, notify_arrival, notify_missed, quiet_hours_start, quiet_hours_end,
			notes, last_invited_at, created_at, updated_at
		FROM school_guardians WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	g, err := scanGuardian(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Guardian{}, apperr.NotFound("school guardian")
	}
	return g, err
}

func (s *Service) loadRoute(ctx context.Context, tenantID, id string) (school.Route, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, code, direction, active, notes, created_at, updated_at
		FROM school_routes WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	rt, err := scanRoute(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Route{}, apperr.NotFound("school route")
	}
	return rt, err
}

func (s *Service) loadStop(ctx context.Context, tenantID, id string) (school.Stop, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, route_id, seq, name, site_id, lat, lng, window_start, window_end,
			geofence_id, radius_m, notes, created_at, updated_at
		FROM school_stops WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	st, err := scanStop(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Stop{}, apperr.NotFound("school stop")
	}
	return st, err
}

func (s *Service) loadAssignment(ctx context.Context, tenantID, id string) (school.Assignment, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, route_id, vehicle_id, driver_id, status, effective_from, effective_to, notes, created_at, updated_at
		FROM school_route_assignments WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	a, err := scanAssignment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Assignment{}, apperr.NotFound("school assignment")
	}
	return a, err
}
