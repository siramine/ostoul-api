package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/fuelanalytics"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service reads fuel logs / distance rollups and manages fuel-card imports.
type Service struct {
	Pool    *pgxpool.Pool
	Fuel    fuelanalytics.FuelLogCreator
	Storage storage.Store
}

func (s *Service) Summary(ctx context.Context, tenantID string, from, to time.Time) (fuelanalytics.Summary, error) {
	from, to = normalizeRange(from, to)
	var out fuelanalytics.Summary
	out.PeriodStart = from
	out.PeriodEnd = to
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(liters),0), COALESCE(sum(cost_mad),0), count(DISTINCT vehicle_id)
		FROM fuel_logs
		WHERE tenant_id=$1 AND logged_at >= $2 AND logged_at < $3`, tenantID, from, to).
		Scan(&out.Liters, &out.CostMAD, &out.VehicleCount)
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(sum(distance_km),0) FROM trips
		WHERE tenant_id=$1 AND status='completed' AND ended_at >= $2 AND ended_at < $3`, tenantID, from, to).
		Scan(&out.DistanceKm)
	if out.DistanceKm <= 0 {
		_ = s.Pool.QueryRow(ctx, `
			SELECT COALESCE(sum(distance_km),0) FROM analytics_distance_day
			WHERE tenant_id=$1 AND day >= $2::date AND day < $3::date`, tenantID, from, to).
			Scan(&out.DistanceKm)
		if out.DistanceKm > 0 {
			out.DataQuality = "distance from daily rollup (not trip-matched)"
		}
	}
	if out.DistanceKm > 0 {
		out.LitersPer100Km = out.Liters * 100 / out.DistanceKm
		out.CostPerKm = out.CostMAD / out.DistanceKm
	}
	if out.Liters == 0 {
		out.DataQuality = "no fuel logs in period"
	}
	rows, err := s.Pool.Query(ctx, `
		WITH days AS (
			SELECT generate_series($2::date, ($3::date - 1), interval '1 day')::date AS day
		),
		fuel AS (
			SELECT logged_at::date AS day, sum(liters) AS liters, sum(cost_mad) AS cost_mad
			FROM fuel_logs
			WHERE tenant_id=$1 AND logged_at >= $2 AND logged_at < $3
			GROUP BY logged_at::date
		),
		dist AS (
			SELECT ended_at::date AS day, sum(distance_km) AS distance_km
			FROM trips
			WHERE tenant_id=$1 AND status='completed' AND ended_at >= $2 AND ended_at < $3
			GROUP BY ended_at::date
		)
		SELECT d.day, COALESCE(f.liters,0), COALESCE(dist.distance_km,0), COALESCE(f.cost_mad,0)
		FROM days d
		LEFT JOIN fuel f ON f.day=d.day
		LEFT JOIN dist ON dist.day=d.day
		ORDER BY d.day`, tenantID, from, to)
	if err != nil {
		return fuelanalytics.Summary{}, err
	}
	defer rows.Close()
	out.Daily = make([]fuelanalytics.DailyPoint, 0)
	for rows.Next() {
		var point fuelanalytics.DailyPoint
		if err := rows.Scan(&point.Day, &point.Liters, &point.DistanceKm, &point.CostMAD); err != nil {
			return fuelanalytics.Summary{}, err
		}
		if point.DistanceKm > 0 {
			point.LPer100 = point.Liters * 100 / point.DistanceKm
		}
		out.Daily = append(out.Daily, point)
	}
	if err := rows.Err(); err != nil {
		return fuelanalytics.Summary{}, err
	}
	return out, nil
}

func (s *Service) ByVehicle(ctx context.Context, tenantID string, from, to time.Time) ([]fuelanalytics.VehicleRow, error) {
	from, to = normalizeRange(from, to)
	rows, err := s.Pool.Query(ctx, `
		WITH fuel AS (
			SELECT vehicle_id, sum(liters) AS liters, sum(cost_mad) AS cost_mad
			FROM fuel_logs
			WHERE tenant_id=$1 AND logged_at >= $2 AND logged_at < $3
			GROUP BY vehicle_id
		),
		dist AS (
			SELECT vehicle_id, COALESCE(sum(distance_km),0) AS distance_km
			FROM trips
			WHERE tenant_id=$1 AND status='completed' AND ended_at >= $2 AND ended_at < $3
			GROUP BY vehicle_id
		)
		SELECT f.vehicle_id, COALESCE(v.plate, f.vehicle_id), f.liters, f.cost_mad, COALESCE(d.distance_km,0)
		FROM fuel f
		LEFT JOIN dist d ON d.vehicle_id = f.vehicle_id
		LEFT JOIN vehicles v ON v.id = f.vehicle_id AND v.tenant_id = $1
		ORDER BY f.cost_mad DESC
		LIMIT 100`, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fuelanalytics.VehicleRow, 0)
	for rows.Next() {
		var r fuelanalytics.VehicleRow
		if err := rows.Scan(&r.VehicleID, &r.Plate, &r.Liters, &r.CostMAD, &r.DistanceKm); err != nil {
			return nil, err
		}
		if r.DistanceKm > 0 {
			r.LitersPer100Km = r.Liters * 100 / r.DistanceKm
			r.CostPerKm = r.CostMAD / r.DistanceKm
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) ProbeSeries(ctx context.Context, tenantID string, opts fuelanalytics.ProbeSeriesOpts) (fuelanalytics.ProbeSeries, error) {
	vehicleID := strings.TrimSpace(opts.VehicleID)
	if vehicleID == "" {
		return fuelanalytics.ProbeSeries{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	from, to := opts.From, opts.To
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.Add(-24 * time.Hour)
	}
	from, to = from.UTC(), to.UTC()
	if !to.After(from) {
		to = from.Add(time.Hour)
	}
	bucket := strings.TrimSpace(opts.Bucket)
	if bucket == "" {
		bucket = "15m"
	}
	var bucketDur time.Duration
	switch bucket {
	case "5m":
		bucketDur = 5 * time.Minute
	case "15m":
		bucketDur = 15 * time.Minute
	case "1h":
		bucketDur = time.Hour
	default:
		return fuelanalytics.ProbeSeries{}, apperr.Validation("invalid bucket", apperr.FieldIssue{Field: "bucket", Issue: "must be 5m, 15m, or 1h"})
	}

	var exists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`,
		vehicleID, tenantID).Scan(&exists); err != nil {
		return fuelanalytics.ProbeSeries{}, err
	}
	if !exists {
		return fuelanalytics.ProbeSeries{}, apperr.NotFound("vehicle")
	}

	out := fuelanalytics.ProbeSeries{
		VehicleID: vehicleID,
		From:      from,
		To:        to,
		Bucket:    bucket,
		Points:    []fuelanalytics.ProbeSeriesPoint{},
	}
	_ = s.Pool.QueryRow(ctx, `
		SELECT fuel_level_pct, fuel_level_updated_at
		FROM vehicle_current_state
		WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(&out.CurrentPct, &out.CurrentUpdatedAt)

	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(BOOL_OR(dm.cap_fuel_probe), false)
		FROM vehicles v
		LEFT JOIN devices d ON d.tenant_id = v.tenant_id AND (
			d.id = NULLIF(v.device_id, '') OR d.vehicle_id = v.id
		)
		LEFT JOIN device_models dm ON dm.tenant_id = v.tenant_id AND dm.name = d.model
		WHERE v.id=$1 AND v.tenant_id=$2`, vehicleID, tenantID).Scan(&out.CapFuelProbe)

	rows, err := s.Pool.Query(ctx, `
		SELECT recorded_at, attributes
		FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2
		  AND recorded_at >= $3 AND recorded_at < $4
		  AND attributes ?| array['fuelLevel','fuel_level','fuel_level_pct','fuelPercent','fuel_pct','fuel','io89','io90']
		ORDER BY recorded_at ASC
		LIMIT 20000`, tenantID, vehicleID, from, to)
	if err != nil {
		return fuelanalytics.ProbeSeries{}, err
	}
	defer rows.Close()

	type agg struct {
		sum     float64
		min     float64
		max     float64
		samples int
		start   time.Time
	}
	buckets := map[int64]*agg{}
	var order []int64
	for rows.Next() {
		var at time.Time
		var raw []byte
		if err := rows.Scan(&at, &raw); err != nil {
			return fuelanalytics.ProbeSeries{}, err
		}
		var attrs map[string]any
		if err := json.Unmarshal(raw, &attrs); err != nil {
			continue
		}
		pct := telemetry.FuelLevelPct(attrs)
		if pct == nil {
			continue
		}
		at = at.UTC()
		key := at.Unix() / int64(bucketDur.Seconds())
		b := buckets[key]
		if b == nil {
			b = &agg{min: *pct, max: *pct, start: time.Unix(key*int64(bucketDur.Seconds()), 0).UTC()}
			buckets[key] = b
			order = append(order, key)
		}
		b.sum += *pct
		b.samples++
		if *pct < b.min {
			b.min = *pct
		}
		if *pct > b.max {
			b.max = *pct
		}
	}
	if err := rows.Err(); err != nil {
		return fuelanalytics.ProbeSeries{}, err
	}
	for _, key := range order {
		b := buckets[key]
		out.Points = append(out.Points, fuelanalytics.ProbeSeriesPoint{
			T:       b.start,
			AvgPct:  math.Round((b.sum/float64(b.samples))*10) / 10,
			MinPct:  b.min,
			MaxPct:  b.max,
			Samples: b.samples,
		})
	}
	return out, nil
}

func (s *Service) ListMappings(ctx context.Context, tenantID string) ([]fuelanalytics.SupplierMapping, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, supplier_name, column_map, created_at, updated_at
		FROM fuel_supplier_mappings
		WHERE tenant_id=$1
		ORDER BY supplier_name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fuelanalytics.SupplierMapping, 0)
	for rows.Next() {
		m, err := scanMapping(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) GetMapping(ctx context.Context, tenantID, id string) (fuelanalytics.SupplierMapping, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, supplier_name, column_map, created_at, updated_at
		FROM fuel_supplier_mappings
		WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	m, err := scanMapping(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return fuelanalytics.SupplierMapping{}, apperr.NotFound("supplier mapping")
	}
	return m, err
}

func (s *Service) CreateMapping(ctx context.Context, tenantID string, in fuelanalytics.CreateMappingInput) (fuelanalytics.SupplierMapping, error) {
	name := strings.TrimSpace(in.SupplierName)
	if name == "" {
		return fuelanalytics.SupplierMapping{}, apperr.Validation("supplierName required", apperr.FieldIssue{Field: "supplierName", Issue: "required"})
	}
	colMap := in.ColumnMap
	if len(colMap) == 0 {
		colMap = fuelanalytics.DefaultMoroccoColumnMap
	}
	if err := fuelanalytics.ValidateColumnMap(colMap); err != nil {
		return fuelanalytics.SupplierMapping{}, apperr.Validation(err.Error(), apperr.FieldIssue{Field: "columnMap", Issue: err.Error()})
	}
	raw, err := json.Marshal(colMap)
	if err != nil {
		return fuelanalytics.SupplierMapping{}, err
	}
	now := time.Now().UTC()
	m := fuelanalytics.SupplierMapping{
		ID: ids.New("fsm"), TenantID: tenantID, SupplierName: name,
		ColumnMap: colMap, CreatedAt: now, UpdatedAt: now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO fuel_supplier_mappings (id, tenant_id, supplier_name, column_map, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		m.ID, tenantID, name, raw, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "fuel_supplier_mappings_tenant_id_supplier_name") ||
			strings.Contains(err.Error(), "unique") {
			return fuelanalytics.SupplierMapping{}, apperr.Conflict("supplier mapping already exists")
		}
		return fuelanalytics.SupplierMapping{}, err
	}
	return m, nil
}

func (s *Service) UpdateMapping(ctx context.Context, tenantID, id string, in fuelanalytics.UpdateMappingInput) (fuelanalytics.SupplierMapping, error) {
	cur, err := s.GetMapping(ctx, tenantID, id)
	if err != nil {
		return fuelanalytics.SupplierMapping{}, err
	}
	if in.SupplierName != nil {
		name := strings.TrimSpace(*in.SupplierName)
		if name == "" {
			return fuelanalytics.SupplierMapping{}, apperr.Validation("supplierName required", apperr.FieldIssue{Field: "supplierName", Issue: "required"})
		}
		cur.SupplierName = name
	}
	if in.ColumnMap != nil {
		if err := fuelanalytics.ValidateColumnMap(*in.ColumnMap); err != nil {
			return fuelanalytics.SupplierMapping{}, apperr.Validation(err.Error(), apperr.FieldIssue{Field: "columnMap", Issue: err.Error()})
		}
		cur.ColumnMap = *in.ColumnMap
	}
	raw, err := json.Marshal(cur.ColumnMap)
	if err != nil {
		return fuelanalytics.SupplierMapping{}, err
	}
	cur.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE fuel_supplier_mappings
		SET supplier_name=$3, column_map=$4, updated_at=$5
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, cur.SupplierName, raw, cur.UpdatedAt)
	if err != nil {
		return fuelanalytics.SupplierMapping{}, err
	}
	return cur, nil
}

func (s *Service) DeleteMapping(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM fuel_supplier_mappings WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("supplier mapping")
	}
	return nil
}

func (s *Service) ImportCSV(ctx context.Context, tenantID string, body []byte, opts fuelanalytics.ImportOpts) (fuelanalytics.ImportResult, error) {
	colMap := opts.ColumnMap
	mappingID := strings.TrimSpace(opts.MappingID)
	if mappingID != "" {
		m, err := s.GetMapping(ctx, tenantID, mappingID)
		if err != nil {
			return fuelanalytics.ImportResult{}, err
		}
		colMap = m.ColumnMap
	}
	if len(colMap) == 0 {
		colMap = fuelanalytics.DefaultMoroccoColumnMap
	}
	if err := fuelanalytics.ValidateColumnMap(colMap); err != nil {
		return fuelanalytics.ImportResult{}, apperr.Validation(err.Error())
	}

	parsed, parseErrs := fuelanalytics.ParseFuelCSV(bytes.NewReader(body), colMap)
	preview := make([]fuelanalytics.PreviewRow, 0, len(parsed)+len(parseErrs))
	rowErrs := append([]fuelanalytics.ImportRowError{}, parseErrs...)
	stats := fuelanalytics.ImportStats{Rows: len(parsed) + len(parseErrs), Skipped: len(parseErrs), Warnings: len(parseErrs)}
	for _, e := range parseErrs {
		preview = append(preview, fuelanalytics.PreviewRow{Line: e.Line, OK: false, Message: e.Message})
	}

	type readyRow struct {
		parsed    fuelanalytics.ParsedRow
		vehicleID string
	}
	ready := make([]readyRow, 0, len(parsed))
	for _, pr := range parsed {
		vid, err := s.findVehicleByPlate(ctx, tenantID, pr.Plate)
		if err != nil {
			msg := "unknown plate: " + pr.Plate
			rowErrs = append(rowErrs, fuelanalytics.ImportRowError{Line: pr.Line, Message: msg})
			stats.Skipped++
			stats.Warnings++
			preview = append(preview, fuelanalytics.PreviewRow{
				Line: pr.Line, Plate: pr.Plate, Liters: pr.Liters, CostMad: pr.CostMad,
				Odometer: pr.Odometer, Notes: pr.Notes, OK: false, Message: msg,
			})
			continue
		}
		loggedAt := ""
		if !pr.LoggedAt.IsZero() {
			loggedAt = pr.LoggedAt.Format(time.RFC3339)
		}
		preview = append(preview, fuelanalytics.PreviewRow{
			Line: pr.Line, Plate: pr.Plate, VehicleID: vid, Liters: pr.Liters, CostMad: pr.CostMad,
			Odometer: pr.Odometer, LoggedAt: loggedAt, Notes: pr.Notes, OK: true,
		})
		ready = append(ready, readyRow{parsed: pr, vehicleID: vid})
	}

	imp := fuelanalytics.Import{
		ID: ids.New("fim"), TenantID: tenantID, MappingID: mappingID,
		DryRun: opts.DryRun, CreatedBy: opts.ActorID, CreatedAt: time.Now().UTC(),
		Errors: rowErrs, Stats: stats,
	}
	if opts.DryRun {
		imp.Status = fuelanalytics.ImportStatusPreview
		imp.Stats.Created = 0
	} else {
		if s.Fuel == nil {
			return fuelanalytics.ImportResult{}, apperr.Unavailable("fuel logs unavailable")
		}
		created := 0
		for _, rr := range ready {
			log := dispatch.FuelLog{
				VehicleID: rr.vehicleID,
				Liters:    rr.parsed.Liters,
				CostMAD:   rr.parsed.CostMad,
				Odometer:  rr.parsed.Odometer,
				Notes:     rr.parsed.Notes,
				LoggedBy:  opts.ActorID,
				LoggedAt:  rr.parsed.LoggedAt,
			}
			if _, err := s.Fuel.CreateFuelLog(ctx, tenantID, log); err != nil {
				msg := err.Error()
				rowErrs = append(rowErrs, fuelanalytics.ImportRowError{Line: rr.parsed.Line, Message: msg})
				imp.Stats.Skipped++
				continue
			}
			created++
		}
		imp.Stats.Created = created
		imp.Errors = rowErrs
		if created == 0 && len(ready) > 0 {
			imp.Status = fuelanalytics.ImportStatusFailed
		} else if created == 0 && len(parsed) == 0 {
			imp.Status = fuelanalytics.ImportStatusFailed
		} else {
			imp.Status = fuelanalytics.ImportStatusCompleted
		}
	}

	filename := opts.Filename
	if filename == "" {
		filename = "fuel-import.csv"
	}
	if s.Storage != nil && len(body) > 0 {
		key := storage.ObjectKey(tenantID, "fuel-import", imp.ID, "csv", filename)
		if err := s.Storage.Put(ctx, key, bytes.NewReader(body), int64(len(body)), "text/csv"); err == nil {
			imp.FileKey = key
		}
	}

	if err := s.insertImport(ctx, imp); err != nil {
		return fuelanalytics.ImportResult{}, err
	}
	return fuelanalytics.ImportResult{Import: imp, Preview: preview}, nil
}

func (s *Service) ListImports(ctx context.Context, tenantID string, limit int) ([]fuelanalytics.Import, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, COALESCE(mapping_id,''), status, COALESCE(file_key,''), stats, errors, dry_run, COALESCE(created_by,''), created_at
		FROM fuel_imports
		WHERE tenant_id=$1
		ORDER BY created_at DESC
		LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fuelanalytics.Import, 0)
	for rows.Next() {
		imp, err := scanImport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, imp)
	}
	return out, rows.Err()
}

func (s *Service) GetImport(ctx context.Context, tenantID, id string) (fuelanalytics.Import, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, COALESCE(mapping_id,''), status, COALESCE(file_key,''), stats, errors, dry_run, COALESCE(created_by,''), created_at
		FROM fuel_imports
		WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	imp, err := scanImport(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return fuelanalytics.Import{}, apperr.NotFound("fuel import")
	}
	return imp, err
}

func (s *Service) findVehicleByPlate(ctx context.Context, tenantID, plate string) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `
		SELECT id FROM vehicles
		WHERE tenant_id=$1 AND lower(replace(plate, ' ', '')) = lower($2)
		LIMIT 1`, tenantID, plate).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("vehicle")
	}
	return id, err
}

func (s *Service) insertImport(ctx context.Context, imp fuelanalytics.Import) error {
	statsRaw, err := json.Marshal(imp.Stats)
	if err != nil {
		return err
	}
	errsRaw, err := json.Marshal(imp.Errors)
	if err != nil {
		return err
	}
	var mappingID *string
	if imp.MappingID != "" {
		mappingID = &imp.MappingID
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO fuel_imports (id, tenant_id, mapping_id, status, file_key, stats, errors, dry_run, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		imp.ID, imp.TenantID, mappingID, imp.Status, imp.FileKey, statsRaw, errsRaw, imp.DryRun, imp.CreatedBy, imp.CreatedAt)
	return err
}

type scannable interface {
	Scan(dest ...any) error
}

func scanMapping(row scannable) (fuelanalytics.SupplierMapping, error) {
	var m fuelanalytics.SupplierMapping
	var raw []byte
	if err := row.Scan(&m.ID, &m.TenantID, &m.SupplierName, &raw, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return m, err
	}
	m.ColumnMap = map[string]string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.ColumnMap)
	}
	return m, nil
}

func scanImport(row scannable) (fuelanalytics.Import, error) {
	var imp fuelanalytics.Import
	var statsRaw, errsRaw []byte
	if err := row.Scan(
		&imp.ID, &imp.TenantID, &imp.MappingID, &imp.Status, &imp.FileKey,
		&statsRaw, &errsRaw, &imp.DryRun, &imp.CreatedBy, &imp.CreatedAt,
	); err != nil {
		return imp, err
	}
	if len(statsRaw) > 0 {
		_ = json.Unmarshal(statsRaw, &imp.Stats)
	}
	if len(errsRaw) > 0 {
		_ = json.Unmarshal(errsRaw, &imp.Errors)
	}
	if imp.Errors == nil {
		imp.Errors = []fuelanalytics.ImportRowError{}
	}
	return imp, nil
}

func normalizeRange(from, to time.Time) (time.Time, time.Time) {
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.Add(-30 * 24 * time.Hour)
	}
	if !to.After(from) {
		to = from.Add(24 * time.Hour)
	}
	return from.UTC(), to.UTC()
}
