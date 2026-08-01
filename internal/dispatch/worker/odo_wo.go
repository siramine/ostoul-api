package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

const ConsumerOdoWO = "dispatch-odo-wo"

// OdoWOWorker opens/blocks work orders when live odometer crosses due thresholds.
type OdoWOWorker struct {
	Pool    *pgxpool.Pool
	Catalog catalog.Service
}

func (w *OdoWOWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypePositionReceived {
		return nil
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerOdoWO, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" || w.Catalog == nil {
		return nil
	}
	attrs, _ := evt.Payload["attributes"].(map[string]any)
	odo, ok := telemetry.AttrFloat(attrs, "odometer", "odo", "totalDistance")
	if !ok || odo <= 0 {
		return nil
	}
	var plate string
	_ = w.Pool.QueryRow(ctx, `SELECT plate FROM vehicles WHERE id=$1 AND tenant_id=$2`, vehicleID, evt.TenantID).Scan(&plate)
	if plate == "" {
		return nil
	}

	// Flip blocks_dispatch on due WOs that are no longer in the future.
	rows, err := w.Pool.Query(ctx, `
		SELECT id, odometer_due FROM work_orders
		WHERE tenant_id=$1 AND (vehicle=$2 OR vehicle=$3)
		  AND status NOT IN ('completed','cancelled')
		  AND odometer_due > 0 AND odometer_due <= $4
		  AND blocks_dispatch=false
		LIMIT 10`, evt.TenantID, vehicleID, plate, odo)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id string
			var due float64
			if err := rows.Scan(&id, &due); err != nil {
				continue
			}
			key := fmt.Sprintf("odo-wo-block:%s:%.0f", id, due)
			claimed, cerr := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerOdoWO+":block", key)
			if cerr != nil || !claimed {
				continue
			}
			_, _ = w.Pool.Exec(ctx, `
				UPDATE work_orders SET blocks_dispatch=true, priority='High'
				WHERE id=$1 AND tenant_id=$2`, id, evt.TenantID)
		}
	}

	// When a WO defines meter_interval_km, open the next due WO after crossing.
	var lastDue, interval float64
	_ = w.Pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(odometer_due),0), COALESCE(MAX(meter_interval_km),0)
		FROM work_orders
		WHERE tenant_id=$1 AND (vehicle=$2 OR vehicle=$3) AND meter_interval_km > 0`,
		evt.TenantID, vehicleID, plate).Scan(&lastDue, &interval)
	if interval <= 0 || lastDue <= 0 {
		return nil
	}
	nextDue := lastDue + interval
	if odo < nextDue {
		return nil
	}
	key := fmt.Sprintf("odo-wo-create:%s:%.0f", vehicleID, nextDue)
	claimed, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerOdoWO+":create", key)
	if err != nil || !claimed {
		return err
	}
	var exists int
	_ = w.Pool.QueryRow(ctx, `
		SELECT count(*) FROM work_orders
		WHERE tenant_id=$1 AND (vehicle=$2 OR vehicle=$3) AND ABS(odometer_due-$4) < 1`,
		evt.TenantID, vehicleID, plate, nextDue).Scan(&exists)
	if exists > 0 {
		return nil
	}
	_, err = w.Catalog.CreateWorkOrder(ctx, evt.TenantID, catalog.WorkOrder{
		Vehicle:         plate,
		Type:            "Scheduled service (odometer)",
		Priority:        "High",
		Due:             time.Now().UTC().Add(7 * 24 * time.Hour).Format("2006-01-02"),
		Status:          "open",
		OdometerDue:     nextDue,
		MeterIntervalKm: interval,
		BlocksDispatch:  true,
	})
	return err
}
