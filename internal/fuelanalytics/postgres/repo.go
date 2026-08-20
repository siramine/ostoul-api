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
	"github.com/ostoul/ostoul-api/internal/geofences"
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
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Overlay idle cost per vehicle from idle_timeout alerts in the period.
	idleRows, err := s.Pool.Query(ctx, `
		SELECT vehicle_id,
		       COALESCE(SUM(EXTRACT(EPOCH FROM COALESCE(resolved_at, now()) - created_at) / 3600), 0) AS idle_h
		FROM alerts
		WHERE tenant_id=$1 AND type='idle_timeout'
		  AND created_at >= $2 AND created_at < $3
		GROUP BY vehicle_id`, tenantID, from, to)
	if err == nil {
		defer idleRows.Close()
		idleMap := map[string]float64{}
		for idleRows.Next() {
			var vid string
			var h float64
			_ = idleRows.Scan(&vid, &h)
			idleMap[vid] = h
		}
		for i := range out {
			if h, ok := idleMap[out[i].VehicleID]; ok {
				out[i].IdleHours = h
				out[i].IdleLiters = h * fuelanalytics.DefaultIdleBurnLPH
				if out[i].Liters > 0 {
					out[i].IdleCostMad = out[i].IdleLiters * (out[i].CostMAD / out[i].Liters)
				}
			}
		}
	}

	return out, nil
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
			createdLog, err := s.Fuel.CreateFuelLog(ctx, tenantID, log)
			if err != nil {
				msg := err.Error()
				rowErrs = append(rowErrs, fuelanalytics.ImportRowError{Line: rr.parsed.Line, Message: msg})
				imp.Stats.Skipped++
				continue
			}
			if err := s.insertTransaction(ctx, fuelanalytics.Transaction{
				ID:                   ids.New("ftr"),
				TenantID:             tenantID,
				ImportID:             imp.ID,
				FuelLogID:            createdLog.ID,
				VehicleID:            rr.vehicleID,
				Plate:                rr.parsed.Plate,
				LoggedAt:             createdLog.LoggedAt,
				Liters:               rr.parsed.Liters,
				CostMad:              rr.parsed.CostMad,
				Odometer:             rr.parsed.Odometer,
				Station:              rr.parsed.Fields[fuelanalytics.FieldStation],
				CardNumber:           rr.parsed.Fields[fuelanalytics.FieldCardNumber],
				Notes:                rr.parsed.Notes,
				ReconciliationStatus: fuelanalytics.TransactionStatusUnmatched,
				CreatedAt:            time.Now().UTC(),
			}); err != nil {
				return fuelanalytics.ImportResult{}, err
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

func (s *Service) ListTransactions(ctx context.Context, tenantID string, opts fuelanalytics.ListTransactionsOpts) ([]fuelanalytics.Transaction, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	from, to := opts.From.UTC(), opts.To.UTC()
	hasRange := !opts.From.IsZero() || !opts.To.IsZero()
	if hasRange {
		from, to = normalizeRange(opts.From, opts.To)
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, import_id, COALESCE(fuel_log_id,''), vehicle_id, plate, logged_at,
		       liters, cost_mad, odometer, COALESCE(station,''), COALESCE(card_number,''),
		       COALESCE(notes,''), reconciliation_status, created_at
		FROM fuel_card_transactions
		WHERE tenant_id=$1
		  AND ($2='' OR vehicle_id=$2)
		  AND ($3='' OR reconciliation_status=$3)
		  AND ($4=false OR (logged_at >= $5 AND logged_at < $6))
		ORDER BY logged_at DESC, created_at DESC
		LIMIT $7`,
		tenantID, strings.TrimSpace(opts.VehicleID), strings.TrimSpace(opts.Status), hasRange, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]fuelanalytics.Transaction, 0)
	for rows.Next() {
		var tr fuelanalytics.Transaction
		if err := rows.Scan(
			&tr.ID, &tr.TenantID, &tr.ImportID, &tr.FuelLogID, &tr.VehicleID, &tr.Plate, &tr.LoggedAt,
			&tr.Liters, &tr.CostMad, &tr.Odometer, &tr.Station, &tr.CardNumber,
			&tr.Notes, &tr.ReconciliationStatus, &tr.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, tr)
	}
	return out, rows.Err()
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

func (s *Service) ReconciliationSummary(ctx context.Context, tenantID string) (fuelanalytics.ReconciliationSummary, error) {
	var rs fuelanalytics.ReconciliationSummary
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE reconciliation_status='unmatched'),
		       count(*) FILTER (WHERE reconciliation_status='matched'),
		       count(*) FILTER (WHERE reconciliation_status='volume_mismatch'),
		       count(*) FILTER (WHERE reconciliation_status='dismissed'),
		       COALESCE(sum(cost_mad),0),
		       COALESCE(sum(cost_mad) FILTER (WHERE reconciliation_status='unmatched'),0)
		FROM fuel_card_transactions WHERE tenant_id=$1`, tenantID).Scan(
		&rs.TotalTransactions, &rs.Unmatched, &rs.Matched, &rs.VolumeMismatch, &rs.Dismissed,
		&rs.TotalCostMad, &rs.UnmatchedCostMad)
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE transaction_id='')
		FROM fuel_fill_events WHERE tenant_id=$1`, tenantID).Scan(
		&rs.TotalFillEvents, &rs.UnmatchedFills)

	// Idle cost attribution from idle_timeout alerts (v1: duration-based with default burn rate).
	var idleHours float64
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(EXTRACT(EPOCH FROM COALESCE(resolved_at, now()) - created_at) / 3600), 0)
		FROM alerts
		WHERE tenant_id=$1 AND type='idle_timeout'`, tenantID).Scan(&idleHours)
	rs.IdleHours = idleHours
	rs.IdleLiters = idleHours * fuelanalytics.DefaultIdleBurnLPH
	rs.IdleDataQuality = "estimated_duration"

	// Derive idle cost from the tenant's average cost-per-liter when we have fuel spend data.
	if rs.TotalCostMad > 0 && rs.IdleLiters > 0 {
		totalLiters := 0.0
		_ = s.Pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(liters), 0) FROM fuel_card_transactions WHERE tenant_id=$1`, tenantID).Scan(&totalLiters)
		if totalLiters > 0 {
			rs.IdleCostMad = rs.IdleLiters * (rs.TotalCostMad / totalLiters)
		}
	}

	return rs, nil
}

// DetectFillEvents scans positions for probe jumps and persists fill events.
// Returns count of new events created. Auto-matches to unmatched transactions.
func (s *Service) DetectFillEvents(ctx context.Context, tenantID string, from, to time.Time) (int, error) {
	from, to = normalizeRange(from, to)
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT vehicle_id FROM fuel_card_transactions
		WHERE tenant_id=$1 AND reconciliation_status='unmatched'
		  AND logged_at >= $2 AND logged_at < $3`, tenantID, from, to)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var vehicleIDs []string
	for rows.Next() {
		var vid string
		_ = rows.Scan(&vid)
		vehicleIDs = append(vehicleIDs, vid)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	created := 0
	for _, vid := range vehicleIDs {
		n, err := s.detectFillsForVehicle(ctx, tenantID, vid, from, to)
		if err != nil {
			continue
		}
		created += n
	}
	return created, nil
}

const minProbeJumpPct = 10.0

func (s *Service) detectFillsForVehicle(ctx context.Context, tenantID, vehicleID string, from, to time.Time) (int, error) {
	posRows, err := s.Pool.Query(ctx, `
		SELECT recorded_at, attributes, lat, lng
		FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2
		  AND recorded_at >= $3 AND recorded_at < $4
		  AND attributes ?| array['fuelLevel','fuel_level','fuel_level_pct','fuelPercent','fuel_pct','fuel','io89','io90']
		ORDER BY recorded_at ASC
		LIMIT 10000`, tenantID, vehicleID, from, to)
	if err != nil {
		return 0, err
	}
	defer posRows.Close()

	type sample struct {
		at   time.Time
		pct  float64
		lat  float64
		lng  float64
	}
	var samples []sample
	for posRows.Next() {
		var at time.Time
		var raw []byte
		var lat, lng float64
		if err := posRows.Scan(&at, &raw, &lat, &lng); err != nil {
			continue
		}
		var attrs map[string]any
		if err := json.Unmarshal(raw, &attrs); err != nil {
			continue
		}
		pct := telemetry.FuelLevelPct(attrs)
		if pct == nil {
			continue
		}
		samples = append(samples, sample{at: at.UTC(), pct: *pct, lat: lat, lng: lng})
	}
	if err := posRows.Err(); err != nil {
		return 0, err
	}

	created := 0
	for i := 1; i < len(samples); i++ {
		prev, cur := samples[i-1], samples[i]
		jump := cur.pct - prev.pct
		if jump < minProbeJumpPct {
			continue
		}
		// Skip if we already have a fill event for this vehicle at this time (±5min).
		var exists bool
		_ = s.Pool.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM fuel_fill_events
			WHERE tenant_id=$1 AND vehicle_id=$2
			  AND detected_at BETWEEN $3 - interval '5 minutes' AND $3 + interval '5 minutes')`,
			tenantID, vehicleID, cur.at).Scan(&exists)
		if exists {
			continue
		}

		fe := fuelanalytics.FillEvent{
			ID:         ids.New("ffe"),
			TenantID:   tenantID,
			VehicleID:  vehicleID,
			Source:     fuelanalytics.FillSourceProbeJump,
			DetectedAt: cur.at,
			FromPct:    prev.pct,
			ToPct:      cur.pct,
			DeltaPct:   jump,
			Lat:        cur.lat,
			Lng:        cur.lng,
			CreatedAt:  time.Now().UTC(),
		}
		if err := s.insertFillEvent(ctx, fe); err != nil {
			continue
		}
		created++

		// Auto-match: find unmatched transaction for this vehicle within ±2h of the fill.
		s.tryAutoMatch(ctx, tenantID, vehicleID, fe)
	}
	return created, nil
}

func (s *Service) tryAutoMatch(ctx context.Context, tenantID, vehicleID string, fe fuelanalytics.FillEvent) {
	var trID string
	var trLiters float64
	err := s.Pool.QueryRow(ctx, `
		SELECT id, liters FROM fuel_card_transactions
		WHERE tenant_id=$1 AND vehicle_id=$2 AND reconciliation_status='unmatched'
		  AND logged_at BETWEEN $3 - interval '2 hours' AND $3 + interval '2 hours'
		ORDER BY ABS(EXTRACT(EPOCH FROM logged_at - $3))
		LIMIT 1`, tenantID, vehicleID, fe.DetectedAt).Scan(&trID, &trLiters)
	if err != nil || trID == "" {
		return
	}

	status := fuelanalytics.TransactionStatusMatched
	if fe.DeltaPct > 0 && trLiters > 0 {
		// Rough volume check: if the card liters differ from the estimated probe-based
		// refill by more than the threshold, flag as volume_mismatch instead.
		// We don't have tank capacity, so this only fires when estLiters is set.
		if fe.EstLiters > 0 {
			diff := math.Abs(trLiters-fe.EstLiters) / trLiters * 100
			if diff > fuelanalytics.DefaultVolumeMismatchPct {
				status = fuelanalytics.TransactionStatusVolumeMismatch
			}
		}
	}

	_, _ = s.Pool.Exec(ctx, `
		UPDATE fuel_card_transactions
		SET reconciliation_status=$3, matched_fill_event_id=$4
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, trID, status, fe.ID)
	_, _ = s.Pool.Exec(ctx, `
		UPDATE fuel_fill_events SET transaction_id=$3 WHERE tenant_id=$1 AND id=$2`,
		tenantID, fe.ID, trID)
}

func (s *Service) MatchTransaction(ctx context.Context, tenantID, transactionID, fillEventID string) error {
	var trExists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM fuel_card_transactions WHERE tenant_id=$1 AND id=$2)`,
		tenantID, transactionID).Scan(&trExists); err != nil {
		return err
	}
	if !trExists {
		return apperr.NotFound("transaction")
	}
	var feExists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM fuel_fill_events WHERE tenant_id=$1 AND id=$2)`,
		tenantID, fillEventID).Scan(&feExists); err != nil {
		return err
	}
	if !feExists {
		return apperr.NotFound("fill event")
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE fuel_card_transactions
		SET reconciliation_status='matched', matched_fill_event_id=$3
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, transactionID, fillEventID)
	if err != nil {
		return err
	}
	_, _ = s.Pool.Exec(ctx, `
		UPDATE fuel_fill_events SET transaction_id=$3 WHERE tenant_id=$1 AND id=$2`,
		tenantID, fillEventID, transactionID)
	return nil
}

func (s *Service) DismissTransaction(ctx context.Context, tenantID, transactionID, note string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE fuel_card_transactions
		SET reconciliation_status='dismissed', dismiss_note=$3
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, transactionID, strings.TrimSpace(note))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("transaction")
	}
	return nil
}

func (s *Service) insertFillEvent(ctx context.Context, fe fuelanalytics.FillEvent) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO fuel_fill_events (
			id, tenant_id, vehicle_id, source, detected_at,
			from_pct, to_pct, delta_pct, est_liters, lat, lng, transaction_id, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		fe.ID, fe.TenantID, fe.VehicleID, fe.Source, fe.DetectedAt,
		fe.FromPct, fe.ToPct, fe.DeltaPct, fe.EstLiters, fe.Lat, fe.Lng, fe.TransactionID, fe.CreatedAt)
	return err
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

func (s *Service) insertTransaction(ctx context.Context, tr fuelanalytics.Transaction) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO fuel_card_transactions (
			id, tenant_id, import_id, fuel_log_id, vehicle_id, plate, logged_at,
			liters, cost_mad, odometer, station, card_number, notes, reconciliation_status, created_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		tr.ID, tr.TenantID, tr.ImportID, tr.FuelLogID, tr.VehicleID, tr.Plate, tr.LoggedAt,
		tr.Liters, tr.CostMad, tr.Odometer, tr.Station, tr.CardNumber, tr.Notes, tr.ReconciliationStatus, tr.CreatedAt)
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

func (s *Service) GetSpendPolicy(ctx context.Context, tenantID string) (fuelanalytics.SpendPolicy, error) {
	p := fuelanalytics.DefaultSpendPolicy(tenantID)
	var geoRaw []byte
	var updatedAt time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT allowed_hours_start, allowed_hours_end, allowed_geofence_ids,
		       max_odometer_jump_km, volume_mismatch_pct, max_liters_per_txn, updated_at
		FROM fuel_spend_policies WHERE tenant_id=$1`, tenantID).Scan(
		&p.AllowedHoursStart, &p.AllowedHoursEnd, &geoRaw,
		&p.MaxOdometerJumpKm, &p.VolumeMismatchPct, &p.MaxLitersPerTxn, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.UpdatedAt = updatedAt
	p.AllowedGeofenceIDs = []string{}
	if len(geoRaw) > 0 {
		_ = json.Unmarshal(geoRaw, &p.AllowedGeofenceIDs)
	}
	return p, nil
}

func (s *Service) UpsertSpendPolicy(ctx context.Context, tenantID string, in fuelanalytics.SpendPolicy) (fuelanalytics.SpendPolicy, error) {
	p := fuelanalytics.DefaultSpendPolicy(tenantID)
	if in.AllowedHoursStart >= 0 && in.AllowedHoursStart <= 23 {
		p.AllowedHoursStart = in.AllowedHoursStart
	}
	if in.AllowedHoursEnd >= 0 && in.AllowedHoursEnd <= 24 {
		p.AllowedHoursEnd = in.AllowedHoursEnd
	}
	if in.AllowedGeofenceIDs != nil {
		p.AllowedGeofenceIDs = in.AllowedGeofenceIDs
	}
	if in.MaxOdometerJumpKm > 0 {
		p.MaxOdometerJumpKm = in.MaxOdometerJumpKm
	}
	if in.VolumeMismatchPct > 0 {
		p.VolumeMismatchPct = in.VolumeMismatchPct
	}
	if in.MaxLitersPerTxn >= 0 {
		p.MaxLitersPerTxn = in.MaxLitersPerTxn
	}
	if p.AllowedGeofenceIDs == nil {
		p.AllowedGeofenceIDs = []string{}
	}
	geoRaw, err := json.Marshal(p.AllowedGeofenceIDs)
	if err != nil {
		return p, err
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO fuel_spend_policies (
			tenant_id, allowed_hours_start, allowed_hours_end, allowed_geofence_ids,
			max_odometer_jump_km, volume_mismatch_pct, max_liters_per_txn, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id) DO UPDATE SET
			allowed_hours_start=EXCLUDED.allowed_hours_start,
			allowed_hours_end=EXCLUDED.allowed_hours_end,
			allowed_geofence_ids=EXCLUDED.allowed_geofence_ids,
			max_odometer_jump_km=EXCLUDED.max_odometer_jump_km,
			volume_mismatch_pct=EXCLUDED.volume_mismatch_pct,
			max_liters_per_txn=EXCLUDED.max_liters_per_txn,
			updated_at=EXCLUDED.updated_at`,
		tenantID, p.AllowedHoursStart, p.AllowedHoursEnd, geoRaw,
		p.MaxOdometerJumpKm, p.VolumeMismatchPct, p.MaxLitersPerTxn, now)
	if err != nil {
		return p, err
	}
	p.UpdatedAt = now
	return p, nil
}

func (s *Service) ResolveFraudException(ctx context.Context, tenantID, transactionID, note, actorID string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE fuel_card_transactions
		SET fraud_status=$3, fraud_resolve_note=$4, fraud_resolved_at=$5, fraud_resolved_by=$6
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, transactionID, fuelanalytics.FraudStatusResolved,
		strings.TrimSpace(note), time.Now().UTC(), strings.TrimSpace(actorID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("transaction")
	}
	return nil
}

func (s *Service) FraudSummary(ctx context.Context, tenantID string) (fuelanalytics.FraudSummary, error) {
	res, err := s.ListFraudExceptions(ctx, tenantID, fuelanalytics.ListFraudOpts{Status: fuelanalytics.FraudStatusOpen, Limit: 500})
	if err != nil {
		return fuelanalytics.FraudSummary{}, err
	}
	return res.Summary, nil
}

func (s *Service) ListFraudExceptions(ctx context.Context, tenantID string, opts fuelanalytics.ListFraudOpts) (fuelanalytics.FraudExceptionsResult, error) {
	out := fuelanalytics.FraudExceptionsResult{
		Summary: fuelanalytics.FraudSummary{ByRisk: map[string]int{}, ByFlag: map[string]int{}},
		Items:   []fuelanalytics.FraudException{},
	}
	policy, err := s.GetSpendPolicy(ctx, tenantID)
	if err != nil {
		return out, err
	}
	statusFilter := strings.TrimSpace(opts.Status)
	if statusFilter == "" {
		statusFilter = fuelanalytics.FraudStatusOpen
	}
	limit := opts.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT t.id, t.import_id, t.vehicle_id, t.plate, t.logged_at, t.liters, t.cost_mad, t.odometer,
		       COALESCE(t.station,''), COALESCE(t.card_number,''), t.reconciliation_status,
		       COALESCE(t.matched_fill_event_id,''), COALESCE(t.fraud_status,'open'),
		       COALESCE(t.fraud_resolve_note,''),
		       fe.id, fe.detected_at, fe.est_liters, fe.lat, fe.lng
		FROM fuel_card_transactions t
		LEFT JOIN fuel_fill_events fe ON fe.tenant_id = t.tenant_id AND (
			fe.id = t.matched_fill_event_id
			OR (t.matched_fill_event_id = '' AND fe.vehicle_id = t.vehicle_id
			    AND fe.detected_at BETWEEN t.logged_at - interval '2 hours' AND t.logged_at + interval '2 hours')
		)
		WHERE t.tenant_id=$1
		  AND ($2='' OR t.vehicle_id=$2)
		  AND ($3='any' OR COALESCE(t.fraud_status,'open')=$3)
		ORDER BY t.logged_at DESC, t.created_at DESC
		LIMIT 500`,
		tenantID, strings.TrimSpace(opts.VehicleID), statusFilter)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	type rawRow struct {
		ex           fuelanalytics.FraudException
		fillID       *string
		fillAt       *time.Time
		fillEst      *float64
		fillLat      *float64
		fillLng      *float64
	}
	// Dedupe join (nearest fill wins): keep first per transaction (ordered by time already; refine below).
	byTxn := map[string]*rawRow{}
	order := make([]string, 0)
	for rows.Next() {
		var r rawRow
		var fillID *string
		var fillAt *time.Time
		var fillEst, fillLat, fillLng *float64
		if err := rows.Scan(
			&r.ex.TransactionID, &r.ex.ImportID, &r.ex.VehicleID, &r.ex.Plate, &r.ex.LoggedAt,
			&r.ex.Liters, &r.ex.CostMad, &r.ex.Odometer, &r.ex.Station, &r.ex.CardNumber,
			&r.ex.ReconciliationStatus, &r.ex.MatchedFillEventID, &r.ex.FraudStatus, &r.ex.FraudResolveNote,
			&fillID, &fillAt, &fillEst, &fillLat, &fillLng,
		); err != nil {
			return out, err
		}
		r.fillID, r.fillAt, r.fillEst, r.fillLat, r.fillLng = fillID, fillAt, fillEst, fillLat, fillLng
		if prev, ok := byTxn[r.ex.TransactionID]; ok {
			// Prefer linked fill, else closer in time.
			prevDelta := math.MaxFloat64
			curDelta := math.MaxFloat64
			if prev.fillAt != nil {
				prevDelta = math.Abs(prev.ex.LoggedAt.Sub(*prev.fillAt).Hours())
			}
			if fillAt != nil {
				curDelta = math.Abs(r.ex.LoggedAt.Sub(*fillAt).Hours())
			}
			preferCur := false
			if r.ex.MatchedFillEventID != "" && fillID != nil && *fillID == r.ex.MatchedFillEventID {
				preferCur = true
			} else if prev.ex.MatchedFillEventID == "" && curDelta < prevDelta {
				preferCur = true
			}
			if preferCur {
				byTxn[r.ex.TransactionID] = &r
			}
			continue
		}
		byTxn[r.ex.TransactionID] = &r
		order = append(order, r.ex.TransactionID)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}

	priorOdo, err := s.priorOdometers(ctx, tenantID)
	if err != nil {
		return out, err
	}
	allowedFences, err := s.loadAllowedGeofences(ctx, tenantID, policy.AllowedGeofenceIDs)
	if err != nil {
		return out, err
	}

	riskFilter := strings.TrimSpace(strings.ToLower(opts.Risk))
	for _, id := range order {
		r := byTxn[id]
		hasFill := r.fillAt != nil
		fillLinked := r.ex.MatchedFillEventID != "" && r.fillID != nil && *r.fillID == r.ex.MatchedFillEventID
		var fillAt time.Time
		var est float64
		if hasFill {
			fillAt = r.fillAt.UTC()
			if r.fillEst != nil {
				est = *r.fillEst
			}
			r.ex.FillDetectedAt = r.fillAt
			r.ex.FillEstLiters = est
			if r.fillLat != nil {
				r.ex.FillLat = *r.fillLat
			}
			if r.fillLng != nil {
				r.ex.FillLng = *r.fillLng
			}
		}
		score := fuelanalytics.ScoreTelematicsMatch(fuelanalytics.TelematicsMatchInput{
			ReconciliationStatus: r.ex.ReconciliationStatus,
			Liters:               r.ex.Liters,
			LoggedAt:             r.ex.LoggedAt.UTC(),
			HasFill:              hasFill,
			FillDetectedAt:       fillAt,
			FillEstLiters:        est,
			FillLinked:           fillLinked,
		})
		r.ex.TelematicsMatchScore = score

		lat, lng := r.ex.FillLat, r.ex.FillLng
		hasLoc := hasFill && (lat != 0 || lng != 0)
		if !hasLoc {
			if plat, plng, ok := s.nearestPosition(ctx, tenantID, r.ex.VehicleID, r.ex.LoggedAt); ok {
				lat, lng = plat, plng
				hasLoc = true
			}
		}
		inside := len(allowedFences) == 0
		if len(allowedFences) > 0 && hasLoc {
			for _, g := range allowedFences {
				if geofences.Contains(g, lat, lng) {
					inside = true
					break
				}
			}
		}

		var volPct float64
		hasVol := false
		if est > 0 && r.ex.Liters > 0 {
			volPct = math.Abs(r.ex.Liters-est) / r.ex.Liters * 100
			hasVol = true
		}
		prior, hasPrior := priorOdo[r.ex.VehicleID+"|"+r.ex.TransactionID]

		flags := fuelanalytics.EvaluateFraudFlags(fuelanalytics.FraudEvalContext{
			Policy:           policy,
			Score:            score,
			ReconStatus:      r.ex.ReconciliationStatus,
			LoggedAt:         r.ex.LoggedAt.UTC(),
			Liters:           r.ex.Liters,
			Odometer:         r.ex.Odometer,
			PriorOdometer:    prior,
			HasPriorOdometer: hasPrior,
			Lat:              lat,
			Lng:              lng,
			HasLocation:      hasLoc,
			InsideAllowedGeo: inside,
			VolumeMismatchPct: volPct,
			HasVolumeCompare: hasVol,
		})
		r.ex.Flags = flags
		r.ex.Risk = fuelanalytics.RiskFromFlags(flags, score)

		if statusFilter == fuelanalytics.FraudStatusOpen || statusFilter == "" {
			if !fuelanalytics.IsOpenFraudCandidate(r.ex.FraudStatus, r.ex.ReconciliationStatus, score, flags) {
				continue
			}
		}

		out.Summary.OpenTotal++
		out.Summary.OpenCostMad += r.ex.CostMad
		out.Summary.ByRisk[r.ex.Risk]++
		for _, f := range flags {
			out.Summary.ByFlag[f]++
		}

		if riskFilter != "" && riskFilter != "all" && r.ex.Risk != riskFilter {
			continue
		}
		if len(out.Items) < limit {
			out.Items = append(out.Items, r.ex)
		}
	}
	return out, nil
}

func (s *Service) priorOdometers(ctx context.Context, tenantID string) (map[string]float64, error) {
	// Map transactionID -> prior odometer for same vehicle (previous logged_at).
	rows, err := s.Pool.Query(ctx, `
		SELECT id, vehicle_id, odometer, logged_at
		FROM fuel_card_transactions
		WHERE tenant_id=$1 AND odometer > 0
		ORDER BY vehicle_id, logged_at ASC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	lastByVehicle := map[string]float64{}
	for rows.Next() {
		var id, vid string
		var odo float64
		var at time.Time
		if err := rows.Scan(&id, &vid, &odo, &at); err != nil {
			return nil, err
		}
		if prev, ok := lastByVehicle[vid]; ok {
			out[vid+"|"+id] = prev
		}
		lastByVehicle[vid] = odo
	}
	return out, rows.Err()
}

func (s *Service) loadAllowedGeofences(ctx context.Context, tenantID string, fenceIDs []string) ([]geofences.Geofence, error) {
	if len(fenceIDs) == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, shape, active, center_lat, center_lng, radius_m, ring
		FROM geofences
		WHERE tenant_id=$1 AND deleted_at IS NULL AND id = ANY($2)`, tenantID, fenceIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]geofences.Geofence, 0)
	for rows.Next() {
		var g geofences.Geofence
		var ringRaw []byte
		if err := rows.Scan(&g.ID, &g.TenantID, &g.Name, &g.Shape, &g.Active,
			&g.CenterLat, &g.CenterLng, &g.RadiusM, &ringRaw); err != nil {
			return nil, err
		}
		if len(ringRaw) > 0 {
			_ = json.Unmarshal(ringRaw, &g.Ring)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Service) nearestPosition(ctx context.Context, tenantID, vehicleID string, at time.Time) (lat, lng float64, ok bool) {
	err := s.Pool.QueryRow(ctx, `
		SELECT lat, lng FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2
		  AND recorded_at BETWEEN $3 - interval '30 minutes' AND $3 + interval '30 minutes'
		ORDER BY ABS(EXTRACT(EPOCH FROM recorded_at - $3))
		LIMIT 1`, tenantID, vehicleID, at.UTC()).Scan(&lat, &lng)
	if err != nil {
		return 0, 0, false
	}
	return lat, lng, true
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
