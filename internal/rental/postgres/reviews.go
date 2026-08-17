package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const customerSelect = `id, tenant_id, name, email, phone, national_id, license_no, docs_notes, blacklisted, notes,
	review_count, completed_agreement_count, avg_punctuality, avg_cleanliness, avg_communication,
	avg_vehicle_respect, avg_overall, rating_updated_at, created_at, updated_at`

const reviewSelect = `id, tenant_id, agreement_id, customer_id, vehicle_id, punctuality, cleanliness, communication,
	vehicle_respect, comment, overall_score, created_by, visibility, created_at`

const flagSelect = `id, tenant_id, review_id, reason, notes, status, created_by, resolved_by, resolved_at, created_at`

func (s *Service) CreateRenterReview(ctx context.Context, tenantID, agreementID, actorID string, in rental.CreateRenterReviewInput) (rental.RenterReview, error) {
	if !rental.ValidRating(in.Punctuality) {
		return rental.RenterReview{}, apperr.Validation("punctuality must be 1–5", apperr.FieldIssue{Field: "punctuality", Issue: "invalid"})
	}
	if !rental.ValidRating(in.Cleanliness) {
		return rental.RenterReview{}, apperr.Validation("cleanliness must be 1–5", apperr.FieldIssue{Field: "cleanliness", Issue: "invalid"})
	}
	if !rental.ValidRating(in.Communication) {
		return rental.RenterReview{}, apperr.Validation("communication must be 1–5", apperr.FieldIssue{Field: "communication", Issue: "invalid"})
	}
	if !rental.ValidRating(in.VehicleRespect) {
		return rental.RenterReview{}, apperr.Validation("vehicleRespect must be 1–5", apperr.FieldIssue{Field: "vehicleRespect", Issue: "invalid"})
	}
	comment := strings.TrimSpace(in.Comment)
	if len(comment) > rental.MaxReviewComment {
		return rental.RenterReview{}, apperr.Validation("comment too long", apperr.FieldIssue{Field: "comment", Issue: "max 2000"})
	}
	a, err := s.loadAgreement(ctx, tenantID, agreementID)
	if err != nil {
		return rental.RenterReview{}, err
	}
	if !rental.IsCompletedStatus(a.Status) {
		return rental.RenterReview{}, apperr.Conflict("review allowed only after return or close")
	}
	now := time.Now().UTC()
	rev := rental.RenterReview{
		ID: ids.New("rrv"), TenantID: tenantID, AgreementID: agreementID,
		CustomerID: a.CustomerID, VehicleID: a.VehicleID,
		Punctuality: in.Punctuality, Cleanliness: in.Cleanliness,
		Communication: in.Communication, VehicleRespect: in.VehicleRespect,
		Comment: comment, OverallScore: rental.OverallScore(in.Punctuality, in.Cleanliness, in.Communication, in.VehicleRespect),
		CreatedBy: actorID, Visibility: rental.ReviewVisible, CreatedAt: now,
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.RenterReview{}, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		INSERT INTO rental_renter_reviews (
			id, tenant_id, agreement_id, customer_id, vehicle_id, punctuality, cleanliness, communication,
			vehicle_respect, comment, overall_score, created_by, visibility, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		rev.ID, tenantID, agreementID, rev.CustomerID, rev.VehicleID,
		rev.Punctuality, rev.Cleanliness, rev.Communication, rev.VehicleRespect,
		rev.Comment, rev.OverallScore, rev.CreatedBy, rev.Visibility, rev.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return rental.RenterReview{}, apperr.Conflict("review already exists")
		}
		return rental.RenterReview{}, err
	}
	if err := recomputeCustomerRatingsTx(ctx, tx, tenantID, a.CustomerID); err != nil {
		return rental.RenterReview{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.RenterReview{}, err
	}
	s.publish(ctx, eventbus.TypeRentalRenterReviewed, tenantID, "rental.renter_review:"+rev.ID, map[string]any{
		"reviewId": rev.ID, "agreementId": a.ID, "customerId": a.CustomerID, "vehicleId": a.VehicleID,
		"overallScore": rev.OverallScore,
	})
	return rev, nil
}

func (s *Service) GetRenterReview(ctx context.Context, tenantID, agreementID string) (rental.RenterReview, error) {
	row := s.Pool.QueryRow(ctx, `SELECT `+reviewSelect+`
		FROM rental_renter_reviews WHERE tenant_id=$1 AND agreement_id=$2`, tenantID, agreementID)
	rev, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.RenterReview{}, apperr.NotFound("rental_renter_review")
	}
	return rev, err
}

func (s *Service) GetCustomerHistory(ctx context.Context, tenantID, customerID string, includeHidden bool) (rental.CustomerHistory, error) {
	c, err := s.loadCustomer(ctx, tenantID, customerID)
	if err != nil {
		return rental.CustomerHistory{}, err
	}
	agreements, err := s.listHistoryAgreements(ctx, tenantID, customerID, 50)
	if err != nil {
		return rental.CustomerHistory{}, err
	}
	reviews, err := s.ListCustomerReviews(ctx, tenantID, customerID, includeHidden, 50)
	if err != nil {
		return rental.CustomerHistory{}, err
	}
	if reviews == nil {
		reviews = []rental.RenterReview{}
	}
	if agreements == nil {
		agreements = []rental.HistoryAgreement{}
	}
	return rental.CustomerHistory{
		Customer:         c,
		Stats:            rental.StatsFromCustomer(c),
		RecentAgreements: agreements,
		RecentReviews:    reviews,
	}, nil
}

func (s *Service) ListCustomerReviews(ctx context.Context, tenantID, customerID string, includeHidden bool, limit int) ([]rental.RenterReview, error) {
	if _, err := s.loadCustomer(ctx, tenantID, customerID); err != nil {
		return nil, err
	}
	limit = clamp(limit)
	q := `SELECT ` + reviewSelect + ` FROM rental_renter_reviews WHERE tenant_id=$1 AND customer_id=$2`
	args := []any{tenantID, customerID}
	if !includeHidden {
		q += ` AND visibility=$3`
		args = append(args, rental.ReviewVisible)
		q += ` ORDER BY created_at DESC LIMIT $4`
		args = append(args, limit)
	} else {
		q += ` ORDER BY created_at DESC LIMIT $3`
		args = append(args, limit)
	}
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.RenterReview, 0)
	for rows.Next() {
		rev, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rev)
	}
	return out, rows.Err()
}

func (s *Service) FlagRenterReview(ctx context.Context, tenantID, reviewID, actorID string, in rental.FlagRenterReviewInput) (rental.ReviewFlag, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return rental.ReviewFlag{}, apperr.Validation("reason required", apperr.FieldIssue{Field: "reason", Issue: "required"})
	}
	if len(reason) > rental.MaxFlagReason {
		return rental.ReviewFlag{}, apperr.Validation("reason too long", apperr.FieldIssue{Field: "reason", Issue: "max 200"})
	}
	notes := strings.TrimSpace(in.Notes)
	if len(notes) > rental.MaxFlagNotes {
		return rental.ReviewFlag{}, apperr.Validation("notes too long", apperr.FieldIssue{Field: "notes", Issue: "max 2000"})
	}
	if _, err := s.loadReviewByID(ctx, tenantID, reviewID); err != nil {
		return rental.ReviewFlag{}, err
	}
	now := time.Now().UTC()
	f := rental.ReviewFlag{
		ID: ids.New("rrf"), TenantID: tenantID, ReviewID: reviewID,
		Reason: reason, Notes: notes, Status: rental.FlagOpen,
		CreatedBy: actorID, CreatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO rental_renter_review_flags (
			id, tenant_id, review_id, reason, notes, status, created_by, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		f.ID, tenantID, reviewID, f.Reason, f.Notes, f.Status, f.CreatedBy, f.CreatedAt,
	)
	if err != nil {
		return rental.ReviewFlag{}, err
	}
	s.publish(ctx, eventbus.TypeRentalRenterReviewFlagged, tenantID, "rental.renter_review_flag:"+f.ID, map[string]any{
		"flagId": f.ID, "reviewId": reviewID, "reason": f.Reason,
	})
	return f, nil
}

func (s *Service) ListReviewFlags(ctx context.Context, tenantID string, f rental.ReviewFlagListFilter) ([]rental.ReviewFlag, error) {
	limit := clamp(f.Limit)
	q := `SELECT ` + flagSelect + ` FROM rental_renter_review_flags WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if st := strings.TrimSpace(f.Status); st != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, st)
		n++
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.ReviewFlag, 0)
	for rows.Next() {
		item, err := scanFlag(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) ResolveReviewFlag(ctx context.Context, tenantID, flagID, actorID string, in rental.ResolveReviewFlagInput) (rental.ReviewFlag, error) {
	st := strings.TrimSpace(in.Status)
	if st == "" {
		st = rental.FlagResolved
	}
	if st != rental.FlagResolved && st != rental.FlagDismissed {
		return rental.ReviewFlag{}, apperr.Validation("status must be resolved or dismissed", apperr.FieldIssue{Field: "status", Issue: "invalid"})
	}
	f, err := s.loadFlag(ctx, tenantID, flagID)
	if err != nil {
		return rental.ReviewFlag{}, err
	}
	if f.Status != rental.FlagOpen {
		return rental.ReviewFlag{}, apperr.Conflict("flag is already resolved")
	}
	now := time.Now().UTC()
	notes := strings.TrimSpace(in.Notes)
	_, err = s.Pool.Exec(ctx, `
		UPDATE rental_renter_review_flags SET
			status=$1, resolved_by=$2, resolved_at=$3,
			notes=CASE WHEN $4<>'' THEN $4 ELSE notes END
		WHERE id=$5 AND tenant_id=$6 AND status=$7`,
		st, actorID, now, notes, flagID, tenantID, rental.FlagOpen,
	)
	if err != nil {
		return rental.ReviewFlag{}, err
	}
	return s.loadFlag(ctx, tenantID, flagID)
}

func (s *Service) SetReviewVisibility(ctx context.Context, tenantID, reviewID, actorID, visibility string) (rental.RenterReview, error) {
	_ = actorID
	vis := strings.TrimSpace(visibility)
	if vis != rental.ReviewVisible && vis != rental.ReviewHidden {
		return rental.RenterReview{}, apperr.Validation("visibility must be visible or hidden", apperr.FieldIssue{Field: "visibility", Issue: "invalid"})
	}
	rev, err := s.loadReviewByID(ctx, tenantID, reviewID)
	if err != nil {
		return rental.RenterReview{}, err
	}
	if rev.Visibility == vis {
		return rev, nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return rental.RenterReview{}, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `UPDATE rental_renter_reviews SET visibility=$1 WHERE id=$2 AND tenant_id=$3`,
		vis, reviewID, tenantID)
	if err != nil {
		return rental.RenterReview{}, err
	}
	if err := recomputeCustomerRatingsTx(ctx, tx, tenantID, rev.CustomerID); err != nil {
		return rental.RenterReview{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return rental.RenterReview{}, err
	}
	rev.Visibility = vis
	return rev, nil
}

func (s *Service) AppendReturnPhoto(ctx context.Context, tenantID, agreementID, key string) (rental.Return, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return rental.Return{}, apperr.Validation("photo key required")
	}
	ret, err := s.GetReturn(ctx, tenantID, agreementID)
	if err != nil {
		return rental.Return{}, err
	}
	if len(ret.PhotoKeys) >= rental.MaxReturnPhotos {
		return rental.Return{}, apperr.Validation("too many return photos", apperr.FieldIssue{Field: "file", Issue: "max 8"})
	}
	for _, existing := range ret.PhotoKeys {
		if existing == key {
			return ret, nil
		}
	}
	photos := append(append([]string{}, ret.PhotoKeys...), key)
	raw, _ := json.Marshal(photos)
	_, err = s.Pool.Exec(ctx, `UPDATE rental_returns SET photo_keys=$1::jsonb WHERE tenant_id=$2 AND agreement_id=$3`,
		string(raw), tenantID, agreementID)
	if err != nil {
		return rental.Return{}, err
	}
	ret.PhotoKeys = photos
	return ret, nil
}

func (s *Service) listHistoryAgreements(ctx context.Context, tenantID, customerID string, limit int) ([]rental.HistoryAgreement, error) {
	limit = clamp(limit)
	rows, err := s.Pool.Query(ctx, `
		SELECT a.id, a.status, a.vehicle_id, a.start_at, a.end_at,
			(rt.id IS NOT NULL) AS has_return,
			(rv.id IS NOT NULL) AS has_review
		FROM rental_agreements a
		LEFT JOIN rental_returns rt ON rt.agreement_id = a.id AND rt.tenant_id = a.tenant_id
		LEFT JOIN rental_renter_reviews rv ON rv.agreement_id = a.id AND rv.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1 AND a.customer_id=$2
		ORDER BY a.created_at DESC
		LIMIT $3`, tenantID, customerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rental.HistoryAgreement, 0)
	for rows.Next() {
		var h rental.HistoryAgreement
		if err := rows.Scan(&h.ID, &h.Status, &h.VehicleID, &h.StartAt, &h.EndAt, &h.HasReturn, &h.HasReview); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) loadReviewByID(ctx context.Context, tenantID, id string) (rental.RenterReview, error) {
	row := s.Pool.QueryRow(ctx, `SELECT `+reviewSelect+` FROM rental_renter_reviews WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	rev, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.RenterReview{}, apperr.NotFound("rental_renter_review")
	}
	return rev, err
}

func (s *Service) loadFlag(ctx context.Context, tenantID, id string) (rental.ReviewFlag, error) {
	row := s.Pool.QueryRow(ctx, `SELECT `+flagSelect+` FROM rental_renter_review_flags WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	f, err := scanFlag(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return rental.ReviewFlag{}, apperr.NotFound("rental_renter_review_flag")
	}
	return f, err
}

func recomputeCustomerRatingsTx(ctx context.Context, tx pgx.Tx, tenantID, customerID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE rental_customers c SET
			review_count = s.cnt,
			avg_punctuality = s.avg_p,
			avg_cleanliness = s.avg_c,
			avg_communication = s.avg_co,
			avg_vehicle_respect = s.avg_v,
			avg_overall = s.avg_o,
			rating_updated_at = now(),
			updated_at = now()
		FROM (
			SELECT
				COUNT(*)::int AS cnt,
				AVG(punctuality)::numeric(3,2) AS avg_p,
				AVG(cleanliness)::numeric(3,2) AS avg_c,
				AVG(communication)::numeric(3,2) AS avg_co,
				AVG(vehicle_respect)::numeric(3,2) AS avg_v,
				AVG(overall_score)::numeric(3,2) AS avg_o
			FROM rental_renter_reviews
			WHERE tenant_id=$1 AND customer_id=$2 AND visibility=$3
		) s
		WHERE c.id=$2 AND c.tenant_id=$1`,
		tenantID, customerID, rental.ReviewVisible)
	return err
}

func incrementCompletedCountTx(ctx context.Context, tx pgx.Tx, tenantID, customerID, fromStatus, toStatus string) error {
	if !rental.ShouldIncrementCompleted(fromStatus, toStatus) {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE rental_customers SET completed_agreement_count = completed_agreement_count + 1, updated_at = now()
		WHERE id=$1 AND tenant_id=$2`, customerID, tenantID)
	return err
}

func scanReview(row scannable) (rental.RenterReview, error) {
	var r rental.RenterReview
	err := row.Scan(&r.ID, &r.TenantID, &r.AgreementID, &r.CustomerID, &r.VehicleID,
		&r.Punctuality, &r.Cleanliness, &r.Communication, &r.VehicleRespect,
		&r.Comment, &r.OverallScore, &r.CreatedBy, &r.Visibility, &r.CreatedAt)
	return r, err
}

func scanFlag(row scannable) (rental.ReviewFlag, error) {
	var f rental.ReviewFlag
	err := row.Scan(&f.ID, &f.TenantID, &f.ReviewID, &f.Reason, &f.Notes, &f.Status,
		&f.CreatedBy, &f.ResolvedBy, &f.ResolvedAt, &f.CreatedAt)
	return f, err
}
