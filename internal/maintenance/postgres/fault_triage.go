package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/maintenance"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// ListFaultTriage returns active VCS fault codes with risk, recommended actions, and open WO links.
func (s *Service) ListFaultTriage(ctx context.Context, tenantID string, f maintenance.FaultTriageFilter) (maintenance.FaultTriageResult, error) {
	out := maintenance.FaultTriageResult{
		Summary: maintenance.FaultTriageSummary{ByRisk: map[string]int{}},
		Items:   []maintenance.FaultTriageItem{},
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT
			v.id,
			v.plate,
			COALESCE(cs.device_id, v.device_id, ''),
			COALESCE(cs.fault_codes, '[]'::jsonb),
			cs.fault_updated_at
		FROM vehicles v
		INNER JOIN vehicle_current_state cs
		  ON cs.vehicle_id = v.id AND cs.tenant_id = v.tenant_id
		WHERE v.tenant_id = $1
		  AND v.deleted_at IS NULL
		  AND jsonb_typeof(cs.fault_codes) = 'array'
		  AND jsonb_array_length(cs.fault_codes) > 0
		ORDER BY v.plate`, tenantID)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	type vehFaults struct {
		vehicleID string
		plate     string
		deviceID  string
		codes     []string
		updatedAt *time.Time
	}
	var vehicles []vehFaults
	for rows.Next() {
		var vf vehFaults
		var raw []byte
		if err := rows.Scan(&vf.vehicleID, &vf.plate, &vf.deviceID, &raw, &vf.updatedAt); err != nil {
			return out, err
		}
		_ = json.Unmarshal(raw, &vf.codes)
		if len(vf.codes) == 0 {
			continue
		}
		vehicles = append(vehicles, vf)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if len(vehicles) == 0 {
		return out, nil
	}

	openIDs, openStatuses, err := s.openFaultWorkOrderMaps(ctx, tenantID)
	if err != nil {
		return out, err
	}
	eventMeta, err := s.faultEventMeta(ctx, tenantID)
	if err != nil {
		return out, err
	}

	riskFilter := strings.ToLower(strings.TrimSpace(f.Risk))
	linkedFilter := strings.ToLower(strings.TrimSpace(f.Linked))
	if linkedFilter == "" {
		linkedFilter = "any"
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))
	vehicleFilter := strings.TrimSpace(f.VehicleID)

	for _, vf := range vehicles {
		if vehicleFilter != "" && vf.vehicleID != vehicleFilter {
			continue
		}
		for _, code := range vf.codes {
			risk, category, action := maintenance.RecommendFault(code)
			if riskFilter != "" && riskFilter != "any" && risk != riskFilter {
				continue
			}
			key := vf.vehicleID + "|" + code
			woID := openIDs[key]
			hasOpen := woID != ""
			switch linkedFilter {
			case "open":
				if !hasOpen {
					continue
				}
			case "none":
				if hasOpen {
					continue
				}
			}
			if q != "" {
				hay := strings.ToLower(vf.plate + " " + code + " " + action.Summary + " " + action.WOType)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			item := maintenance.FaultTriageItem{
				VehicleID:         vf.vehicleID,
				Vehicle:           vf.plate,
				DeviceID:          vf.deviceID,
				Code:              code,
				Risk:              risk,
				Category:          category,
				RecommendedAction: action,
				LastSeenAt:        vf.updatedAt,
			}
			if meta, ok := eventMeta[key]; ok {
				item.EventID = meta.eventID
				item.FirstSeenAt = meta.firstSeen
				if item.LastSeenAt == nil {
					item.LastSeenAt = meta.lastSeen
				}
			}
			if hasOpen {
				item.OpenWorkOrderID = woID
				item.OpenWorkOrderStatus = openStatuses[key]
			} else {
				out.Summary.Unlinked++
			}
			out.Items = append(out.Items, item)
			out.Summary.ByRisk[risk]++
		}
	}

	sortFaultItems(out.Items)
	out.Summary.Total = len(out.Items)
	return out, nil
}

type faultEventInfo struct {
	eventID   string
	firstSeen *time.Time
	lastSeen  *time.Time
}

func (s *Service) faultEventMeta(ctx context.Context, tenantID string) (map[string]faultEventInfo, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT vehicle_id, attrs->>'code' AS code, id, at
		FROM device_diagnostic_events
		WHERE tenant_id = $1
		  AND kind = 'fault_code'
		  AND COALESCE(attrs->>'code', '') <> ''
		ORDER BY at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]faultEventInfo{}
	for rows.Next() {
		var vehicleID, code, id string
		var at time.Time
		if err := rows.Scan(&vehicleID, &code, &id, &at); err != nil {
			return nil, err
		}
		key := vehicleID + "|" + strings.ToUpper(code)
		atCopy := at
		cur, ok := out[key]
		if !ok {
			out[key] = faultEventInfo{eventID: id, firstSeen: &atCopy, lastSeen: &atCopy}
			continue
		}
		// Newest-first: keep earliest as firstSeen.
		cur.firstSeen = &atCopy
		out[key] = cur
	}
	return out, rows.Err()
}

func (s *Service) openFaultWorkOrderMaps(ctx context.Context, tenantID string) (ids map[string]string, statuses map[string]string, err error) {
	ids = map[string]string{}
	statuses = map[string]string{}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, COALESCE(vehicle_id, ''), UPPER(source_fault_code), status
		FROM work_orders
		WHERE tenant_id = $1
		  AND deleted_at IS NULL
		  AND source_fault_code <> ''
		  AND LOWER(status) NOT IN ('completed', 'cancelled', 'canceled', 'closed')
		ORDER BY due NULLS LAST, id`, tenantID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, vehicleID, code, status string
		if err := rows.Scan(&id, &vehicleID, &code, &status); err != nil {
			return nil, nil, err
		}
		if vehicleID == "" || code == "" {
			continue
		}
		key := vehicleID + "|" + code
		if _, exists := ids[key]; exists {
			continue
		}
		ids[key] = id
		statuses[key] = status
	}
	return ids, statuses, rows.Err()
}

func sortFaultItems(items []maintenance.FaultTriageItem) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			a, b := items[i], items[j]
			ra, rb := maintenance.RiskRank(a.Risk), maintenance.RiskRank(b.Risk)
			swap := false
			if ra != rb {
				swap = ra > rb
			} else if a.Vehicle != b.Vehicle {
				swap = a.Vehicle > b.Vehicle
			} else {
				swap = a.Code > b.Code
			}
			if swap {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}

// CreateFaultWorkOrder creates (or returns existing open) catalog WO linked to a fault code.
func (s *Service) CreateFaultWorkOrder(ctx context.Context, tenantID string, in maintenance.CreateFaultWorkOrderInput) (maintenance.FaultWorkOrderResult, error) {
	vehicleID := strings.TrimSpace(in.VehicleID)
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if vehicleID == "" || code == "" {
		return maintenance.FaultWorkOrderResult{}, apperr.Validation("vehicleId and code are required")
	}
	_, _, action := maintenance.RecommendFault(code)

	var plate string
	err := s.Pool.QueryRow(ctx, `
		SELECT plate FROM vehicles
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, vehicleID, tenantID).Scan(&plate)
	if err != nil {
		return maintenance.FaultWorkOrderResult{}, apperr.NotFound("vehicle")
	}
	if strings.TrimSpace(plate) == "" {
		return maintenance.FaultWorkOrderResult{}, apperr.Validation("vehicle has no plate")
	}

	var existingID, existingType, existingPriority, existingDue, existingAssignee, existingStatus string
	err = s.Pool.QueryRow(ctx, `
		SELECT id, type, priority, COALESCE(due,''), COALESCE(assignee,''), status
		FROM work_orders
		WHERE tenant_id=$1 AND vehicle_id=$2 AND UPPER(source_fault_code)=$3
		  AND deleted_at IS NULL
		  AND LOWER(status) NOT IN ('completed', 'cancelled', 'canceled', 'closed')
		ORDER BY due NULLS LAST, id
		LIMIT 1`, tenantID, vehicleID, code).Scan(
		&existingID, &existingType, &existingPriority, &existingDue, &existingAssignee, &existingStatus)
	if err == nil && existingID != "" {
		return maintenance.FaultWorkOrderResult{
			WorkOrderID: existingID,
			Created:     false,
			Action:      action,
			WorkOrder: maintenance.MaterializedWO{
				ID:             existingID,
				TenantID:       tenantID,
				Vehicle:        plate,
				VehicleID:      vehicleID,
				Type:           existingType,
				Priority:       existingPriority,
				Due:            existingDue,
				Assignee:       existingAssignee,
				Status:         existingStatus,
				ApprovalStatus: maintenance.ApprovalDraft,
			},
		}, nil
	}

	due := strings.TrimSpace(in.Due)
	if due == "" {
		due = time.Now().UTC().Add(7 * 24 * time.Hour).Format("2006-01-02")
	}
	assignee := strings.TrimSpace(in.Assignee)
	woType := action.WOType
	if note := strings.TrimSpace(in.Note); note != "" {
		woType = woType + " — " + note
		if len(woType) > 200 {
			woType = woType[:200]
		}
	}
	woID := ids.New("wo")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO work_orders (
			id, tenant_id, vehicle, type, priority, due, assignee, status, cost,
			blocks_dispatch, vehicle_id, source_fault_code, approval_status
		) VALUES ($1,$2,$3,$4,$5,$6,$7,'open','',$8,$9,$10,$11)`,
		woID, tenantID, plate, woType, action.WOPriority, due, assignee,
		action.BlocksDispatch, vehicleID, code, maintenance.ApprovalDraft)
	if err != nil {
		return maintenance.FaultWorkOrderResult{}, err
	}
	return maintenance.FaultWorkOrderResult{
		WorkOrderID: woID,
		Created:     true,
		Action:      action,
		WorkOrder: maintenance.MaterializedWO{
			ID:             woID,
			TenantID:       tenantID,
			Vehicle:        plate,
			VehicleID:      vehicleID,
			Type:           woType,
			Priority:       action.WOPriority,
			Due:            due,
			Assignee:       assignee,
			Status:         "open",
			ApprovalStatus: maintenance.ApprovalDraft,
		},
	}, nil
}
