package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/gdpr"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Store claims GDPR request rows.
type Store struct {
	Pool *pgxpool.Pool
}

func (s *Store) ClaimQueued(ctx context.Context, limit int) ([]gdpr.Request, error) {
	if limit <= 0 {
		limit = 5
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, tenant_id, type, subject, status, requested, due,
		       COALESCE(error,''), COALESCE(result_summary,''), processed_at,
		       COALESCE(artifact_key,''), COALESCE(artifact_content_type,''), COALESCE(artifact_file_name,'')
		FROM gdpr_requests
		WHERE status = 'queued'
		ORDER BY requested
		FOR UPDATE SKIP LOCKED
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []gdpr.Request
	var ids []string
	for rows.Next() {
		var g gdpr.Request
		var processed *time.Time
		if err := rows.Scan(
			&g.ID, &g.TenantID, &g.Type, &g.Subject, &g.Status, &g.Requested, &g.Due,
			&g.Error, &g.ResultSummary, &processed,
			&g.ArtifactKey, &g.ArtifactContentType, &g.ArtifactFileName,
		); err != nil {
			return nil, err
		}
		if processed != nil {
			g.ProcessedAt = processed.UTC().Format(time.RFC3339)
		}
		out = append(out, g)
		ids = append(ids, g.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE gdpr_requests SET status='processing' WHERE id = ANY($1)`, ids); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Status = "processing"
	}
	return out, nil
}

func (s *Store) MarkCompleted(ctx context.Context, id string, result gdpr.ProcessResult) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE gdpr_requests
		SET status='completed',
		    result_summary=$2,
		    error='',
		    processed_at=now(),
		    artifact_key=COALESCE(NULLIF($3,''), artifact_key),
		    artifact_content_type=COALESCE(NULLIF($4,''), artifact_content_type),
		    artifact_file_name=COALESCE(NULLIF($5,''), artifact_file_name)
		WHERE id=$1`, id, result.Summary, result.ArtifactKey, result.ArtifactContentType, result.ArtifactFileName)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("gdpr request")
	}
	return nil
}

func (s *Store) MarkHeld(ctx context.Context, id, errMsg string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE gdpr_requests
		SET status='held', error=$2, processed_at=now()
		WHERE id=$1`, id, errMsg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("gdpr request")
	}
	return nil
}

func (s *Store) Get(ctx context.Context, tenantID, id string) (gdpr.Request, error) {
	var g gdpr.Request
	var processed *time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, type, subject, status, requested, due,
		       COALESCE(error,''), COALESCE(result_summary,''), processed_at,
		       COALESCE(artifact_key,''), COALESCE(artifact_content_type,''), COALESCE(artifact_file_name,'')
		FROM gdpr_requests WHERE tenant_id=$1 AND id=$2`, tenantID, id).Scan(
		&g.ID, &g.TenantID, &g.Type, &g.Subject, &g.Status, &g.Requested, &g.Due,
		&g.Error, &g.ResultSummary, &processed,
		&g.ArtifactKey, &g.ArtifactContentType, &g.ArtifactFileName,
	)
	if err != nil {
		return gdpr.Request{}, apperr.NotFound("gdpr request")
	}
	if processed != nil {
		g.ProcessedAt = processed.UTC().Format(time.RFC3339)
	}
	return g, nil
}

// Processor performs export/erase against Postgres and optional object storage.
type Processor struct {
	Pool    *pgxpool.Pool
	Storage storage.Store
}

func (p *Processor) Process(ctx context.Context, req gdpr.Request) (gdpr.ProcessResult, error) {
	switch strings.ToLower(strings.TrimSpace(req.Type)) {
	case "export", "":
		return p.exportSubject(ctx, req)
	case "deletion", "erase", "erasure":
		summary, err := p.eraseSubject(ctx, req)
		if err != nil {
			return gdpr.ProcessResult{}, err
		}
		return gdpr.ProcessResult{Summary: summary}, nil
	default:
		return gdpr.ProcessResult{}, fmt.Errorf("unknown gdpr type %q", req.Type)
	}
}

func (p *Processor) exportSubject(ctx context.Context, req gdpr.Request) (gdpr.ProcessResult, error) {
	payload, summary, err := p.buildExport(ctx, req)
	if err != nil {
		return gdpr.ProcessResult{}, err
	}
	result := gdpr.ProcessResult{Summary: summary}
	if p.Storage == nil {
		return result, nil
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return gdpr.ProcessResult{}, err
	}
	fileName := "gdpr-export.json"
	key := storage.ObjectKey(req.TenantID, "gdpr", req.ID, "export", fileName)
	if err := p.Storage.Put(ctx, key, bytes.NewReader(raw), int64(len(raw)), "application/json"); err != nil {
		return gdpr.ProcessResult{}, fmt.Errorf("store export artifact: %w", err)
	}
	result.ArtifactKey = key
	result.ArtifactContentType = "application/json"
	result.ArtifactFileName = fileName
	result.Summary = summary + "; artifact stored"
	return result, nil
}

func (p *Processor) buildExport(ctx context.Context, req gdpr.Request) (map[string]any, string, error) {
	kind, ref := splitSubject(req.Subject)
	out := map[string]any{
		"requestId":  req.ID,
		"tenantId":   req.TenantID,
		"subject":    req.Subject,
		"exportedAt": time.Now().UTC().Format(time.RFC3339),
	}
	switch kind {
	case "user":
		userID, email, name, status, err := p.resolveTenantUser(ctx, req.TenantID, ref)
		if err != nil {
			return nil, "", err
		}
		out["user"] = map[string]any{"id": userID, "email": email, "name": name, "status": status}
		var orgEmail, orgRole, orgStatus string
		_ = p.Pool.QueryRow(ctx, `
			SELECT email, role, status FROM org_users
			WHERE tenant_id=$1 AND (user_id=$2 OR email=$3)
			LIMIT 1`, req.TenantID, userID, email).Scan(&orgEmail, &orgRole, &orgStatus)
		if orgEmail != "" {
			out["orgUser"] = map[string]any{"email": orgEmail, "role": orgRole, "status": orgStatus}
		}
		return out, fmt.Sprintf("export user email=%s name=%s status=%s", email, name, status), nil
	case "driver":
		var id, name, phone, status string
		err := p.Pool.QueryRow(ctx, `
			SELECT id, COALESCE(name,''), COALESCE(phone,''), COALESCE(status,'')
			FROM drivers WHERE id=$1 AND tenant_id=$2`, ref, req.TenantID).
			Scan(&id, &name, &phone, &status)
		if err != nil {
			return nil, "", fmt.Errorf("driver subject not found: %s", ref)
		}
		out["driver"] = map[string]any{"id": id, "name": name, "phone": phone, "status": status}
		msgs, _ := p.listDriverMessages(ctx, req.TenantID, id)
		if len(msgs) > 0 {
			out["messages"] = msgs
		}
		return out, fmt.Sprintf("export driver id=%s name=%s status=%s", id, name, status), nil
	case "tenant", "org":
		if ref != "" && ref != req.TenantID {
			return nil, "", fmt.Errorf("tenant export subject must match request tenant")
		}
		out["tenant"] = map[string]any{"id": req.TenantID}
		return out, fmt.Sprintf("export tenant id=%s", req.TenantID), nil
	case "student":
		var id, first, last, ext, grade, className, status, medical, notes string
		err := p.Pool.QueryRow(ctx, `
			SELECT id, COALESCE(first_name,''), COALESCE(last_name,''), COALESCE(external_ref,''),
			       COALESCE(grade,''), COALESCE(class_name,''), COALESCE(status,''),
			       COALESCE(medical_notes,''), COALESCE(notes,'')
			FROM school_students WHERE id=$1 AND tenant_id=$2`, ref, req.TenantID).
			Scan(&id, &first, &last, &ext, &grade, &className, &status, &medical, &notes)
		if err != nil {
			return nil, "", fmt.Errorf("student subject not found: %s", ref)
		}
		out["student"] = map[string]any{
			"id": id, "firstName": first, "lastName": last, "externalRef": ext,
			"grade": grade, "className": className, "status": status,
			"medicalNotes": medical, "notes": notes,
		}
		linkRows, _ := p.Pool.Query(ctx, `
			SELECT l.guardian_id, COALESCE(g.name,''), COALESCE(l.relationship,''), l.primary_contact
			FROM school_guardian_links l
			LEFT JOIN school_guardians g ON g.id=l.guardian_id AND g.tenant_id=l.tenant_id
			WHERE l.tenant_id=$1 AND l.student_id=$2
			LIMIT 50`, req.TenantID, id)
		if linkRows != nil {
			defer linkRows.Close()
			var links []map[string]any
			for linkRows.Next() {
				var gid, gname, rel string
				var primary bool
				if err := linkRows.Scan(&gid, &gname, &rel, &primary); err != nil {
					return nil, "", err
				}
				links = append(links, map[string]any{
					"guardianId": gid, "guardianName": gname, "relationship": rel, "primaryContact": primary,
				})
			}
			if len(links) > 0 {
				out["guardianLinks"] = links
			}
		}
		var attCount int
		_ = p.Pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM school_attendance WHERE tenant_id=$1 AND student_id=$2`, req.TenantID, id).Scan(&attCount)
		out["attendanceCount"] = attCount
		return out, fmt.Sprintf("export student id=%s name=%s %s status=%s", id, first, last, status), nil
	case "guardian":
		var id, name, email, phone, notes string
		var notifyEmail, notifySMS, notifyPush, notifyBoarded, notifyArrival, notifyMissed bool
		var qStart, qEnd string
		err := p.Pool.QueryRow(ctx, `
			SELECT id, COALESCE(name,''), COALESCE(email,''), COALESCE(phone,''), COALESCE(notes,''),
			       notify_email, notify_sms, notify_push, notify_boarded, notify_arrival, notify_missed,
			       COALESCE(quiet_hours_start,''), COALESCE(quiet_hours_end,'')
			FROM school_guardians WHERE id=$1 AND tenant_id=$2`, ref, req.TenantID).
			Scan(&id, &name, &email, &phone, &notes,
				&notifyEmail, &notifySMS, &notifyPush, &notifyBoarded, &notifyArrival, &notifyMissed,
				&qStart, &qEnd)
		if err != nil {
			return nil, "", fmt.Errorf("guardian subject not found: %s", ref)
		}
		out["guardian"] = map[string]any{
			"id": id, "name": name, "email": email, "phone": phone, "notes": notes,
			"notifyEmail": notifyEmail, "notifySms": notifySMS, "notifyPush": notifyPush,
			"notifyBoarded": notifyBoarded, "notifyArrival": notifyArrival, "notifyMissed": notifyMissed,
			"quietHoursStart": qStart, "quietHoursEnd": qEnd,
		}
		linkRows, _ := p.Pool.Query(ctx, `
			SELECT l.student_id, COALESCE(s.first_name,''), COALESCE(s.last_name,''), COALESCE(l.relationship,''), l.primary_contact
			FROM school_guardian_links l
			LEFT JOIN school_students s ON s.id=l.student_id AND s.tenant_id=l.tenant_id
			WHERE l.tenant_id=$1 AND l.guardian_id=$2
			LIMIT 50`, req.TenantID, id)
		if linkRows != nil {
			defer linkRows.Close()
			var links []map[string]any
			for linkRows.Next() {
				var sid, first, last, rel string
				var primary bool
				if err := linkRows.Scan(&sid, &first, &last, &rel, &primary); err != nil {
					return nil, "", err
				}
				links = append(links, map[string]any{
					"studentId": sid, "firstName": first, "lastName": last,
					"relationship": rel, "primaryContact": primary,
				})
			}
			if len(links) > 0 {
				out["studentLinks"] = links
			}
		}
		tokRows, _ := p.Pool.Query(ctx, `
			SELECT id, platform, app_id, created_at, updated_at
			FROM mobile_push_tokens
			WHERE tenant_id=$1 AND subject_type='guardian' AND subject_id=$2
			LIMIT 20`, req.TenantID, id)
		if tokRows != nil {
			defer tokRows.Close()
			var toks []map[string]any
			for tokRows.Next() {
				var tid, platform, appID string
				var created, updated time.Time
				if err := tokRows.Scan(&tid, &platform, &appID, &created, &updated); err != nil {
					return nil, "", err
				}
				toks = append(toks, map[string]any{
					"id": tid, "platform": platform, "appId": appID,
					"createdAt": created.UTC().Format(time.RFC3339),
					"updatedAt": updated.UTC().Format(time.RFC3339),
				})
			}
			if len(toks) > 0 {
				out["pushTokens"] = toks
			}
		}
		var challengeCount int
		_ = p.Pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM school_guardian_auth_challenges WHERE guardian_id=$1`, id).Scan(&challengeCount)
		out["authChallengeCount"] = challengeCount
		return out, fmt.Sprintf("export guardian id=%s email=%s", id, email), nil
	default:
		return nil, "", fmt.Errorf("unsupported export subject %q (use user:{id|email}, driver:{id}, student:{id}, guardian:{id}, or tenant:{id})", req.Subject)
	}
}

func (p *Processor) listDriverMessages(ctx context.Context, tenantID, driverID string) ([]map[string]any, error) {
	rows, err := p.Pool.Query(ctx, `
		SELECT id, body, channel, status, created_at
		FROM driver_messages WHERE tenant_id=$1 AND driver_id=$2
		ORDER BY created_at DESC LIMIT 200`, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, body, channel, status string
		var created time.Time
		if err := rows.Scan(&id, &body, &channel, &status, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"id": id, "body": body, "channel": channel, "status": status,
			"createdAt": created.UTC().Format(time.RFC3339),
		})
	}
	return out, rows.Err()
}

func (p *Processor) eraseSubject(ctx context.Context, req gdpr.Request) (string, error) {
	kind, ref := splitSubject(req.Subject)
	switch kind {
	case "user":
		return p.eraseUser(ctx, req.TenantID, ref)
	case "driver":
		tag, err := p.Pool.Exec(ctx, `
			UPDATE drivers
			SET name = 'erased', phone = '', status = 'erased'
			WHERE id=$1 AND tenant_id=$2`, ref, req.TenantID)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			return "", fmt.Errorf("driver subject not found: %s", ref)
		}
		// Anonymize message bodies for the driver.
		_, _ = p.Pool.Exec(ctx, `
			UPDATE driver_messages SET body = '[erased]'
			WHERE tenant_id=$1 AND driver_id=$2`, req.TenantID, ref)
		// Clear position attributes that may hold PII (driver name/phone in attrs).
		_, _ = p.Pool.Exec(ctx, `
			UPDATE positions
			SET attributes = attributes - 'driverName' - 'driverPhone' - 'phone' - 'email' - 'driver'
			WHERE tenant_id=$1
			  AND vehicle_id IN (
			    SELECT id FROM vehicles WHERE tenant_id=$1 AND driver_id=$2
			  )`, req.TenantID, ref)
		return fmt.Sprintf("erased driver %s (+ messages + position attrs)", ref), nil
	case "tenant", "org":
		return p.eraseTenant(ctx, req.TenantID, ref)
	case "student":
		return p.eraseStudent(ctx, req.TenantID, ref)
	case "guardian":
		return p.eraseGuardian(ctx, req.TenantID, ref)
	default:
		return "", fmt.Errorf("unsupported erase subject %q (use user:…, driver:…, student:…, guardian:…, or tenant:…)", req.Subject)
	}
}

func (p *Processor) eraseStudent(ctx context.Context, tenantID, ref string) (string, error) {
	tag, err := p.Pool.Exec(ctx, `
		UPDATE school_students
		SET first_name = 'erased', last_name = 'erased', external_ref = '',
		    medical_notes = '', notes = '', status = 'erased', updated_at = now()
		WHERE id=$1 AND tenant_id=$2`, ref, tenantID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", fmt.Errorf("student subject not found: %s", ref)
	}
	_, _ = p.Pool.Exec(ctx, `
		UPDATE school_share_links SET revoked_at = COALESCE(revoked_at, now()), updated_at = now()
		WHERE tenant_id=$1 AND student_id=$2 AND revoked_at IS NULL`, tenantID, ref)
	return fmt.Sprintf("erased student %s (+ revoked share links)", ref), nil
}

func (p *Processor) eraseGuardian(ctx context.Context, tenantID, ref string) (string, error) {
	tag, err := p.Pool.Exec(ctx, `
		UPDATE school_guardians
		SET name = 'erased', email = '', phone = '', notes = '',
		    notify_email = false, notify_sms = false, notify_push = false,
		    notify_boarded = false, notify_arrival = false, notify_missed = false,
		    quiet_hours_start = '', quiet_hours_end = '', updated_at = now()
		WHERE id=$1 AND tenant_id=$2`, ref, tenantID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", fmt.Errorf("guardian subject not found: %s", ref)
	}
	_, _ = p.Pool.Exec(ctx, `
		DELETE FROM school_guardian_auth_challenges WHERE guardian_id=$1`, ref)
	_, _ = p.Pool.Exec(ctx, `
		DELETE FROM mobile_push_tokens
		WHERE tenant_id=$1 AND subject_type='guardian' AND subject_id=$2`, tenantID, ref)
	_, _ = p.Pool.Exec(ctx, `
		UPDATE school_share_links SET revoked_at = COALESCE(revoked_at, now()), updated_at = now()
		WHERE tenant_id=$1 AND guardian_id=$2 AND revoked_at IS NULL`, tenantID, ref)
	return fmt.Sprintf("erased guardian %s (+ challenges, push tokens, share links)", ref), nil
}

// eraseTenant anonymizes org-wide PII for offboarding. Prefer DELETE/anonymize over
// breaking Timescale constraints on positions.
func (p *Processor) eraseTenant(ctx context.Context, tenantID, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref != "" && ref != tenantID {
		return "", fmt.Errorf("tenant subject %q does not match request tenant %s", ref, tenantID)
	}

	tag, err := p.Pool.Exec(ctx, `
		UPDATE tenants
		SET name = CASE
		      WHEN name LIKE 'erased-%' THEN name
		      ELSE 'erased-' || id
		    END,
		    plan = 'starter'
		WHERE id = $1`, tenantID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", fmt.Errorf("tenant not found: %s", tenantID)
	}
	_, _ = p.Pool.Exec(ctx, `
		INSERT INTO subscriptions (tenant_id, plan, status, updated_at)
		VALUES ($1, 'starter', 'suspended', now())
		ON CONFLICT (tenant_id) DO UPDATE
		SET status = 'suspended', plan = 'starter', updated_at = now()`, tenantID)

	rows, err := p.Pool.Query(ctx, `
		SELECT COALESCE(user_id, ''), email FROM org_users
		WHERE tenant_id = $1 AND lower(status) <> 'erased'`, tenantID)
	if err != nil {
		return "", err
	}
	type seat struct{ userID, email string }
	var seats []seat
	for rows.Next() {
		var s seat
		if err := rows.Scan(&s.userID, &s.email); err != nil {
			rows.Close()
			return "", err
		}
		seats = append(seats, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}

	erasedUsers := 0
	for _, s := range seats {
		ref := s.email
		if ref == "" {
			ref = s.userID
		}
		if ref == "" {
			continue
		}
		if _, err := p.eraseUser(ctx, tenantID, ref); err != nil {
			// Membership-only rows may already be gone; continue.
			if !strings.Contains(err.Error(), "not found") {
				return "", err
			}
		} else {
			erasedUsers++
		}
	}

	// Membership rows without org_users catalog entry.
	memRows, err := p.Pool.Query(ctx, `
		SELECT user_id FROM tenant_memberships WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return "", err
	}
	var memIDs []string
	for memRows.Next() {
		var uid string
		if err := memRows.Scan(&uid); err != nil {
			memRows.Close()
			return "", err
		}
		memIDs = append(memIDs, uid)
	}
	memRows.Close()
	for _, uid := range memIDs {
		if _, err := p.eraseUser(ctx, tenantID, uid); err != nil && !strings.Contains(err.Error(), "not found") {
			return "", err
		}
	}

	_, _ = p.Pool.Exec(ctx, `
		UPDATE drivers SET name = 'erased', phone = '', status = 'erased'
		WHERE tenant_id = $1 AND status <> 'erased'`, tenantID)
	_, _ = p.Pool.Exec(ctx, `
		UPDATE driver_messages SET body = '[erased]' WHERE tenant_id = $1`, tenantID)

	tripTag, _ := p.Pool.Exec(ctx, `DELETE FROM trips WHERE tenant_id = $1`, tenantID)
	_, _ = p.Pool.Exec(ctx, `
		UPDATE positions
		SET attributes = COALESCE(attributes, '{}'::jsonb)
		  - 'driverName' - 'driverPhone' - 'phone' - 'email' - 'driver'
		WHERE tenant_id = $1`, tenantID)
	jobTag, _ := p.Pool.Exec(ctx, `
		UPDATE jobs
		SET status = 'cancelled',
		    customer_name = CASE WHEN customer_name = '' THEN '' ELSE 'erased' END,
		    notes = CASE WHEN notes = '' THEN notes ELSE '[erased]' END,
		    updated_at = now()
		WHERE tenant_id = $1
		  AND lower(status) NOT IN ('cancelled', 'canceled', 'completed')`, tenantID)

	return fmt.Sprintf(
		"erased tenant %s (users≈%d, trips=%d, jobs_soft=%d)",
		tenantID, erasedUsers, tripTag.RowsAffected(), jobTag.RowsAffected(),
	), nil
}

// resolveTenantUser finds a login only when the subject belongs to tenantID
// (tenant_memberships and/or org_users). Prevents cross-tenant GDPR lookups.
func (p *Processor) resolveTenantUser(ctx context.Context, tenantID, ref string) (id, email, name, status string, err error) {
	err = p.Pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, u.status
		FROM users u
		WHERE (u.email = $2 OR u.id = $2)
		  AND (
		    EXISTS (
		      SELECT 1 FROM tenant_memberships m
		      WHERE m.user_id = u.id AND m.tenant_id = $1
		    )
		    OR EXISTS (
		      SELECT 1 FROM org_users ou
		      WHERE ou.tenant_id = $1
		        AND (ou.user_id = u.id OR ou.email = u.email)
		    )
		  )
		LIMIT 1`, tenantID, ref).Scan(&id, &email, &name, &status)
	if err != nil {
		return "", "", "", "", fmt.Errorf("user subject not found in tenant: %s", ref)
	}
	return id, email, name, status, nil
}

// eraseUser anonymizes membership PII for one tenant only. The global users row
// is erased only when the subject has no remaining memberships in other tenants.
func (p *Processor) eraseUser(ctx context.Context, tenantID, ref string) (string, error) {
	userID, email, _, _, err := p.resolveTenantUser(ctx, tenantID, ref)
	if err != nil {
		return "", err
	}

	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE org_users
		SET name = 'erased',
		    email = 'erased_' || id || '@invalid.local',
		    status = 'erased',
		    user_id = NULL
		WHERE tenant_id = $1 AND (user_id = $2 OR email = $3)`, tenantID, userID, email); err != nil {
		return "", err
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM tenant_memberships WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID); err != nil {
		return "", err
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM notifications WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID); err != nil {
		return "", err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE audit_entries
		SET actor = 'erased'
		WHERE tenant_id = $1 AND (actor = $2 OR actor = $3)`, tenantID, userID, email); err != nil {
		return "", err
	}

	var remaining int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM tenant_memberships WHERE user_id = $1`, userID).Scan(&remaining); err != nil {
		return "", err
	}
	var remainingOrg int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM org_users WHERE user_id = $1`, userID).Scan(&remainingOrg); err != nil {
		return "", err
	}

	wipedLogin := false
	if remaining == 0 && remainingOrg == 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE users
			SET name = 'erased',
			    email = 'erased_' || id || '@invalid.local',
			    password_hash = '',
			    status = 'erased'
			WHERE id = $1`, userID)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			return "", fmt.Errorf("user subject not found in tenant: %s", ref)
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO jwt_user_revocations (user_id, revoked_before)
			VALUES ($1, now())
			ON CONFLICT (user_id) DO UPDATE
			SET revoked_before = GREATEST(jwt_user_revocations.revoked_before, EXCLUDED.revoked_before)`, userID)
		wipedLogin = true
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	if wipedLogin {
		return fmt.Sprintf("erased user %s in tenant %s (login wiped; no remaining memberships)", userID, tenantID), nil
	}
	return fmt.Sprintf("erased user %s membership in tenant %s (login retained for other tenants)", userID, tenantID), nil
}

func splitSubject(subject string) (kind, ref string) {
	s := strings.TrimSpace(subject)
	if i := strings.Index(s, ":"); i > 0 {
		return strings.ToLower(s[:i]), strings.TrimSpace(s[i+1:])
	}
	if strings.Contains(s, "@") {
		return "user", s
	}
	return "unknown", s
}
