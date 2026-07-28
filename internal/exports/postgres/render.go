package postgres

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Renderer builds CSV/JSON exports from Postgres tables.
type Renderer struct {
	Pool *pgxpool.Pool
}

func (r *Renderer) Render(ctx context.Context, tenantID, resource, format string, _ json.RawMessage) (string, []byte, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" || format == "xlsx" {
		format = "csv"
	}
	headers, rows, err := r.query(ctx, tenantID, resource)
	if err != nil {
		return "", nil, err
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	base := fmt.Sprintf("ostoul-%s-%s-%s", tenantID, resource, stamp)
	switch format {
	case "json":
		b, err := json.MarshalIndent(map[string]any{
			"resource": resource,
			"tenantId": tenantID,
			"columns":  headers,
			"rows":     rows,
		}, "", "  ")
		return base + ".json", b, err
	default:
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write(headers)
		for _, row := range rows {
			_ = w.Write(row)
		}
		w.Flush()
		return base + ".csv", buf.Bytes(), w.Error()
	}
}

func (r *Renderer) query(ctx context.Context, tenantID, resource string) ([]string, [][]string, error) {
	switch strings.ToLower(resource) {
	case "vehicles":
		return r.scan(ctx, `
			SELECT id, plate, model, status, fleet_id, driver_id, device_id
			FROM vehicles WHERE tenant_id=$1 ORDER BY plate`, tenantID,
			[]string{"id", "plate", "model", "status", "fleetId", "driverId", "deviceId"})
	case "drivers":
		return r.scan(ctx, `
			SELECT id, name, status, vehicle_plate, phone, license, safety::text
			FROM drivers WHERE tenant_id=$1 ORDER BY name`, tenantID,
			[]string{"id", "name", "status", "vehiclePlate", "phone", "license", "safety"})
	case "devices":
		return r.scan(ctx, `
			SELECT id, imei, serial, model, vehicle_id, state, firmware
			FROM devices WHERE tenant_id=$1 ORDER BY imei`, tenantID,
			[]string{"id", "imei", "serial", "model", "vehicleId", "state", "firmware"})
	case "trips":
		return r.scan(ctx, `
			SELECT id, vehicle_id, driver_id, status, started_at::text,
			       COALESCE(ended_at::text,''), COALESCE(distance_km,0)::text
			FROM trips WHERE tenant_id=$1 ORDER BY started_at DESC LIMIT 5000`, tenantID,
			[]string{"id", "vehicleId", "driverId", "status", "startedAt", "endedAt", "distanceKm"})
	case "alerts":
		return r.scan(ctx, `
			SELECT id, severity, type, vehicle_id, status, created_at::text
			FROM alerts WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 5000`, tenantID,
			[]string{"id", "severity", "type", "vehicleId", "status", "createdAt"})
	case "audit":
		return r.scan(ctx, `
			SELECT id, actor, action, entity, time, ip
			FROM audit_entries WHERE tenant_id=$1 ORDER BY time DESC LIMIT 5000`, tenantID,
			[]string{"id", "actor", "action", "entity", "time", "ip"})
	case "ota":
		return r.scan(ctx, `
			SELECT id, name, model, firmware, targets::text, progress::text, success::text, failed::text, status, created_by
			FROM ota_campaigns WHERE tenant_id=$1 ORDER BY name`, tenantID,
			[]string{"id", "name", "model", "firmware", "targets", "progress", "success", "failed", "status", "createdBy"})
	case "compliance":
		return r.scan(ctx, `
			SELECT id, entity, entity_type, doc, expiry, status
			FROM compliance_docs WHERE tenant_id=$1 ORDER BY entity`, tenantID,
			[]string{"id", "entity", "entityType", "doc", "expiry", "status"})
	case "overview", "generic", "":
		return r.scan(ctx, `
			SELECT 'vehicles' AS resource, COUNT(*)::text AS count FROM vehicles WHERE tenant_id=$1
			UNION ALL SELECT 'devices', COUNT(*)::text FROM devices WHERE tenant_id=$1
			UNION ALL SELECT 'alerts_active', COUNT(*)::text FROM alerts WHERE tenant_id=$1 AND status='active'
			UNION ALL SELECT 'trips', COUNT(*)::text FROM trips WHERE tenant_id=$1`, tenantID,
			[]string{"resource", "count"})
	default:
		headers := []string{"resource", "note"}
		return headers, [][]string{{resource, "unsupported resource; empty export"}}, nil
	}
}

func (r *Renderer) scan(ctx context.Context, sql string, tenantID string, headers []string) ([]string, [][]string, error) {
	rows, err := r.Pool.Query(ctx, sql, tenantID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	cols := len(headers)
	var out [][]string
	for rows.Next() {
		vals := make([]any, cols)
		ptrs := make([]any, cols)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, err
		}
		row := make([]string, cols)
		for i, v := range vals {
			if v == nil {
				row[i] = ""
				continue
			}
			row[i] = fmt.Sprint(v)
		}
		out = append(out, row)
	}
	return headers, out, rows.Err()
}
