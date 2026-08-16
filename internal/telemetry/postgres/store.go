package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Store persists positions and can write outbox rows in the same transaction.
type Store struct {
	Pool *pgxpool.Pool
	// AfterPositionTx runs inside the insert TX after a new position row is written
	// (used to dual-write vehicle_current_state so live map does not wait on Kafka).
	AfterPositionTx func(ctx context.Context, tx pgx.Tx, p telemetry.Position) error
	// AfterPositionsTx dual-writes many VCS rows in one round-trip when set (preferred for batches).
	AfterPositionsTx func(ctx context.Context, tx pgx.Tx, positions []telemetry.Position) error
	// Metrics optionally records stage timings for the insert TX.
	Metrics interface {
		Observe(name string, seconds float64, labels map[string]string)
	}
}

func (s *Store) Insert(ctx context.Context, p telemetry.Position) error {
	return s.InsertWithEvent(ctx, p, nil)
}

// InsertWithEvent inserts a position and optionally an outbox envelope atomically.
func (s *Store) InsertWithEvent(ctx context.Context, p telemetry.Position, evt *eventbus.Envelope) error {
	return s.InsertBatchWithEvents(ctx, []telemetry.Position{p}, []*eventbus.Envelope{evt})
}

// InsertBatchWithEvents inserts many positions (+ VCS dual-write + outbox) in one TX.
// events[i] corresponds to positions[i] (nil skips outbox for that row).
// Uses bulk UNNEST inserts + batched VCS upserts to cut SQL round-trips.
func (s *Store) InsertBatchWithEvents(ctx context.Context, positions []telemetry.Position, events []*eventbus.Envelope) error {
	if len(positions) == 0 {
		return nil
	}
	if len(events) > 0 && len(events) != len(positions) {
		return apperr.Validation("events length must match positions")
	}
	prepared := make([]telemetry.Position, len(positions))
	preparedEvts := make([]*eventbus.Envelope, len(positions))
	for i, p := range positions {
		if p.ID == "" {
			p.ID = ids.New("pos")
		}
		if p.ReceivedAt.IsZero() {
			p.ReceivedAt = time.Now().UTC()
		}
		prepared[i] = p
		if len(events) > i && events[i] != nil {
			cp := *events[i]
			if cp.IdempotencyKey == "" {
				cp.IdempotencyKey = p.ID
			}
			preparedEvts[i] = &cp
		}
	}

	txStart := time.Now()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	stage := time.Now()
	inserted, err := insertPositionsBulk(ctx, tx, prepared)
	if err != nil {
		return err
	}
	insertPos := time.Since(stage)

	newPositions := make([]telemetry.Position, 0, len(inserted))
	newEvents := make([]eventbus.Envelope, 0, len(inserted))
	for i, p := range prepared {
		if !inserted[p.ID] {
			continue
		}
		newPositions = append(newPositions, p)
		if preparedEvts[i] != nil {
			newEvents = append(newEvents, *preparedEvts[i])
		}
	}

	var applyState, insertOutbox time.Duration
	if len(newPositions) > 0 {
		if s.AfterPositionsTx != nil {
			stage = time.Now()
			if err := s.AfterPositionsTx(ctx, tx, newPositions); err != nil {
				return err
			}
			applyState = time.Since(stage)
		} else if s.AfterPositionTx != nil {
			stage = time.Now()
			for _, p := range newPositions {
				if err := s.AfterPositionTx(ctx, tx, p); err != nil {
					return err
				}
			}
			applyState = time.Since(stage)
		}
		if len(newEvents) > 0 {
			stage = time.Now()
			if err := (outbox.Writer{}).InsertBatch(ctx, tx, newEvents); err != nil {
				return err
			}
			insertOutbox = time.Since(stage)
		}
	}

	if s.Metrics != nil {
		s.Metrics.Observe("ostoul_ingest_stage_duration", insertPos.Seconds(), map[string]string{"stage": "insert_position"})
		if applyState > 0 {
			s.Metrics.Observe("ostoul_ingest_stage_duration", applyState.Seconds(), map[string]string{"stage": "apply_state"})
		}
		if insertOutbox > 0 {
			s.Metrics.Observe("ostoul_ingest_stage_duration", insertOutbox.Seconds(), map[string]string{"stage": "insert_outbox"})
		}
		s.Metrics.Observe("ostoul_ingest_stage_duration", time.Since(txStart).Seconds(), map[string]string{"stage": "sql_total"})
		if setter, ok := s.Metrics.(interface {
			Set(name string, value float64, labels map[string]string)
		}); ok {
			setter.Set("ostoul_ingest_apply_batch_size", float64(len(prepared)), nil)
		}
	}

	commitStart := time.Now()
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.Metrics != nil {
		s.Metrics.Observe("ostoul_ingest_stage_duration", time.Since(commitStart).Seconds(), map[string]string{"stage": "commit"})
		s.Metrics.Observe("ostoul_ingest_stage_duration", time.Since(txStart).Seconds(), map[string]string{"stage": "tx_total"})
		for _, p := range prepared {
			if p.RecordedAt.IsZero() {
				continue
			}
			lag := time.Since(p.RecordedAt).Seconds()
			if lag >= 0 {
				s.Metrics.Observe("ostoul_position_pipeline_delay", lag, nil)
			}
		}
		// Gate §5.4 path counters (hot/warm ready for P2/P3; today all emits are hot).
		if adder, ok := s.Metrics.(interface {
			Add(name string, n int64, labels map[string]string)
		}); ok {
			received := int64(len(prepared))
			persisted := int64(len(newPositions))
			duplicate := received - persisted
			adder.Add("ostoul_positions_received_total", received, nil)
			adder.Add("ostoul_positions_persisted_total", persisted, nil)
			if duplicate > 0 {
				adder.Add("ostoul_positions_skipped_total", duplicate, map[string]string{"reason": "duplicate"})
			}
			hotEvents := int64(len(newEvents))
			adder.Add("ostoul_position_events_emitted_total", hotEvents, map[string]string{"path": "hot"})
			// warm stays at 0 until coalesced emit path exists (P3).
		} else if incer, ok := s.Metrics.(interface {
			Inc(name string, labels map[string]string)
		}); ok {
			for range prepared {
				incer.Inc("ostoul_positions_received_total", nil)
			}
			for range newPositions {
				incer.Inc("ostoul_positions_persisted_total", nil)
			}
			for i := 0; i < len(prepared)-len(newPositions); i++ {
				incer.Inc("ostoul_positions_skipped_total", map[string]string{"reason": "duplicate"})
			}
			for range newEvents {
				incer.Inc("ostoul_position_events_emitted_total", map[string]string{"path": "hot"})
			}
		}
	}
	return nil
}

// insertPositionsBulk inserts positions via UNNEST and returns the set of newly inserted ids.
func insertPositionsBulk(ctx context.Context, tx pgx.Tx, positions []telemetry.Position) (map[string]bool, error) {
	n := len(positions)
	idsArr := make([]string, n)
	tenants := make([]string, n)
	devices := make([]string, n)
	vehicles := make([]string, n)
	lats := make([]float64, n)
	lngs := make([]float64, n)
	speeds := make([]float64, n)
	headings := make([]float64, n)
	alts := make([]float64, n)
	igns := make([]pgtype.Bool, n)
	recorded := make([]time.Time, n)
	received := make([]time.Time, n)
	attrs := make([]string, n)
	for i, p := range positions {
		idsArr[i] = p.ID
		tenants[i] = p.TenantID
		devices[i] = p.DeviceID
		vehicles[i] = p.VehicleID
		lats[i] = p.Lat
		lngs[i] = p.Lng
		speeds[i] = p.SpeedKmh
		headings[i] = p.Heading
		alts[i] = p.AltitudeM
		if p.Ignition != nil {
			igns[i] = pgtype.Bool{Bool: *p.Ignition, Valid: true}
		}
		recorded[i] = p.RecordedAt
		received[i] = p.ReceivedAt
		b, _ := json.Marshal(p.Attributes)
		if len(b) == 0 || string(b) == "null" {
			b = []byte("{}")
		}
		attrs[i] = string(b)
	}
	rows, err := tx.Query(ctx, `
		INSERT INTO positions (
			id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m,
			ignition, recorded_at, received_at, attributes
		)
		SELECT id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m,
		       ignition, recorded_at, received_at, attributes::jsonb
		FROM UNNEST(
			$1::text[], $2::text[], $3::text[], $4::text[],
			$5::float8[], $6::float8[], $7::float8[], $8::float8[], $9::float8[],
			$10::bool[], $11::timestamptz[], $12::timestamptz[], $13::text[]
		) AS t(
			id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m,
			ignition, recorded_at, received_at, attributes
		)
		ON CONFLICT (id, recorded_at) DO NOTHING
		RETURNING id`,
		idsArr, tenants, devices, vehicles, lats, lngs, speeds, headings, alts,
		igns, recorded, received, attrs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool, n)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) LatestByVehicle(ctx context.Context, tenantID, vehicleID string) (telemetry.Position, error) {
	// Latest fix always comes from positions (ingest path). current_state may lag the outbox relay.
	var p telemetry.Position
	var attrs []byte
	var ign *bool
	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m,
		       ignition, recorded_at, received_at, attributes
		FROM positions WHERE tenant_id=$1 AND vehicle_id=$2
		ORDER BY recorded_at DESC LIMIT 1`, tenantID, vehicleID).
		Scan(&p.ID, &p.TenantID, &p.DeviceID, &p.VehicleID, &p.Lat, &p.Lng, &p.SpeedKmh, &p.Heading, &p.AltitudeM,
			&ign, &p.RecordedAt, &p.ReceivedAt, &attrs)
	if err != nil {
		return telemetry.Position{}, apperr.NotFound("position")
	}
	p.Ignition = ign
	_ = json.Unmarshal(attrs, &p.Attributes)
	return p, nil
}

func (s *Store) History(ctx context.Context, tenantID, vehicleID string, from, to time.Time) ([]telemetry.Position, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m,
		       ignition, recorded_at, received_at, attributes
		FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2
		  AND ($3::timestamptz IS NULL OR recorded_at >= $3)
		  AND ($4::timestamptz IS NULL OR recorded_at <= $4)
		ORDER BY recorded_at ASC`, tenantID, vehicleID, nullTime(from), nullTime(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPositions(rows)
}

func (s *Store) ListLatest(ctx context.Context, tenantID string, limit int) ([]telemetry.Position, error) {
	if limit <= 0 {
		limit = 100
	}
	// Live latest comes from vehicle_current_state (~1 row/vehicle). History stays on positions.
	rows, err := s.Pool.Query(ctx, `
		SELECT vehicle_id, tenant_id, device_id, lat, lng, speed_kmh, heading, ignition,
		       attributes, last_position_at, updated_at
		FROM vehicle_current_state
		WHERE tenant_id=$1 AND lat IS NOT NULL AND lng IS NOT NULL
		ORDER BY last_position_at DESC NULLS LAST
		LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]telemetry.Position, 0)
	for rows.Next() {
		var p telemetry.Position
		var attrs []byte
		var ign *bool
		var lastPos, updated *time.Time
		if err := rows.Scan(&p.VehicleID, &p.TenantID, &p.DeviceID, &p.Lat, &p.Lng, &p.SpeedKmh, &p.Heading, &ign,
			&attrs, &lastPos, &updated); err != nil {
			return nil, err
		}
		p.Ignition = ign
		_ = json.Unmarshal(attrs, &p.Attributes)
		p.ID = "vcs:" + p.VehicleID
		if lastPos != nil {
			p.RecordedAt = *lastPos
		}
		if updated != nil {
			p.ReceivedAt = *updated
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanPositions(rows pgx.Rows) ([]telemetry.Position, error) {
	out := make([]telemetry.Position, 0)
	for rows.Next() {
		var p telemetry.Position
		var attrs []byte
		var ign *bool
		if err := rows.Scan(&p.ID, &p.TenantID, &p.DeviceID, &p.VehicleID, &p.Lat, &p.Lng, &p.SpeedKmh, &p.Heading, &p.AltitudeM,
			&ign, &p.RecordedAt, &p.ReceivedAt, &attrs); err != nil {
			return nil, err
		}
		p.Ignition = ign
		_ = json.Unmarshal(attrs, &p.Attributes)
		out = append(out, p)
	}
	return out, rows.Err()
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// TxalStore is used by ingestion when outbox is required.
type TxalStore interface {
	InsertWithEvent(ctx context.Context, p telemetry.Position, evt *eventbus.Envelope) error
}
