package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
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
	if p.ID == "" {
		p.ID = ids.New("pos")
	}
	if p.ReceivedAt.IsZero() {
		p.ReceivedAt = time.Now().UTC()
	}
	attrs, _ := json.Marshal(p.Attributes)
	if attrs == nil {
		attrs = []byte("{}")
	}

	txStart := time.Now()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	stage := time.Now()
	tag, err := tx.Exec(ctx, `
		INSERT INTO positions (
			id, tenant_id, device_id, vehicle_id, lat, lng, speed_kmh, heading, altitude_m,
			ignition, recorded_at, received_at, attributes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (id, recorded_at) DO NOTHING`,
		p.ID, p.TenantID, p.DeviceID, p.VehicleID, p.Lat, p.Lng, p.SpeedKmh, p.Heading, p.AltitudeM,
		p.Ignition, p.RecordedAt, p.ReceivedAt, attrs)
	if err != nil {
		return err
	}
	if s.Metrics != nil {
		s.Metrics.Observe("ostoul_ingest_stage_duration", time.Since(stage).Seconds(), map[string]string{"stage": "insert_position"})
	}
	// Duplicate position id: skip outbox so consumers are not re-notified.
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}

	if s.AfterPositionTx != nil {
		stage = time.Now()
		if err := s.AfterPositionTx(ctx, tx, p); err != nil {
			return err
		}
		if s.Metrics != nil {
			s.Metrics.Observe("ostoul_ingest_stage_duration", time.Since(stage).Seconds(), map[string]string{"stage": "apply_state"})
		}
	}

	if evt != nil {
		if evt.IdempotencyKey == "" {
			evt.IdempotencyKey = p.ID
		}
		stage = time.Now()
		if err := (outbox.Writer{}).Insert(ctx, tx, *evt); err != nil {
			return err
		}
		if s.Metrics != nil {
			s.Metrics.Observe("ostoul_ingest_stage_duration", time.Since(stage).Seconds(), map[string]string{"stage": "insert_outbox"})
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.Metrics != nil {
		s.Metrics.Observe("ostoul_ingest_stage_duration", time.Since(txStart).Seconds(), map[string]string{"stage": "tx_total"})
		// End-to-end freshness proxy: device fix time → commit.
		if !p.RecordedAt.IsZero() {
			lag := time.Since(p.RecordedAt).Seconds()
			if lag >= 0 {
				s.Metrics.Observe("ostoul_position_pipeline_delay", lag, nil)
			}
		}
	}
	return nil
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
