package postgres

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/maintenance"
)

type woDueRow struct {
	id, vehicle, vehicleID, typ, priority, due, assignee, status string
	blocksDispatch                                               bool
	odometerDue, engineHoursDue                                  float64
	templateID, templateName                                     string
}

type scheduleGapRow struct {
	scheduleID, vehicleID, templateID, plate, templateName, serviceType string
	nextDueHours, currentHours, intervalHours                           float64
}

// ListPMDue returns overdue/due-soon open work orders and hour-schedule PM gaps.
func (s *Service) ListPMDue(ctx context.Context, tenantID string) (maintenance.PMDueResult, error) {
	now := time.Now().UTC()
	daysBefore := maintenance.DefaultPMDueDaysBefore()
	settings, err := s.GetReminderSettings(ctx, tenantID)
	if err == nil && settings.DaysBefore > 0 {
		daysBefore = settings.DaysBefore
	}

	items := make([]maintenance.PMDueItem, 0)
	summary := maintenance.PMDueSummary{}

	woRows, err := s.queryOpenWorkOrders(ctx, tenantID)
	if err != nil {
		return maintenance.PMDueResult{}, err
	}
	vehicleMeters := s.loadVehicleMeters(ctx, tenantID, woRows)

	for _, wo := range woRows {
		urgency := maintenance.ClassifyWorkOrderUrgency(wo.status, wo.due, daysBefore, now)
		meterUrgency := classifyMeterUrgency(wo, vehicleMeters[wo.vehicleID], vehicleMeters[wo.vehicle])
		urgency = maxUrgency(urgency, meterUrgency)
		if urgency == "" {
			continue
		}
		item := maintenance.PMDueItem{
			ID:              wo.id,
			Kind:            maintenance.PMDueKindWorkOrder,
			Urgency:         urgency,
			VehicleID:       wo.vehicleID,
			Vehicle:         wo.vehicle,
			TemplateID:      wo.templateID,
			TemplateName:    wo.templateName,
			WorkOrderID:     wo.id,
			ServiceType:     wo.typ,
			Due:             wo.due,
			BlocksDispatch:  wo.blocksDispatch,
			Priority:        wo.priority,
			Assignee:        wo.assignee,
			WorkOrderStatus: wo.status,
		}
		if wo.engineHoursDue > 0 {
			h := vehicleMeters[wo.vehicleID].engineHours
			if h <= 0 {
				h = vehicleMeters[wo.vehicle].engineHours
			}
			if h > 0 && wo.engineHoursDue <= h {
				item.Detail = fmt.Sprintf("%.0fh due / %.0fh current", wo.engineHoursDue, h)
			}
		} else if wo.odometerDue > 0 {
			odo := vehicleMeters[wo.vehicleID].odometer
			if odo <= 0 {
				odo = vehicleMeters[wo.vehicle].odometer
			}
			if odo > 0 && wo.odometerDue <= odo {
				item.Detail = fmt.Sprintf("%.0f km due / %.0f km current", wo.odometerDue, odo)
			}
		}
		items = append(items, item)
		bumpSummary(&summary, item)
	}

	gaps, err := s.queryHourScheduleGaps(ctx, tenantID)
	if err != nil {
		return maintenance.PMDueResult{}, err
	}
	for _, g := range gaps {
		item := maintenance.PMDueItem{
			ID:           "gap:" + g.scheduleID,
			Kind:         maintenance.PMDueKindScheduleGap,
			Urgency:      maintenance.PMDueUrgencyOverdue,
			VehicleID:    g.vehicleID,
			Vehicle:      g.plate,
			TemplateID:   g.templateID,
			TemplateName: g.templateName,
			ScheduleID:   g.scheduleID,
			ServiceType:  g.serviceType,
			Due:          fmt.Sprintf("%.0fh", g.nextDueHours),
			Detail:       fmt.Sprintf("%.0fh due / %.0fh current", g.nextDueHours, g.currentHours),
		}
		items = append(items, item)
		bumpSummary(&summary, item)
	}

	sort.Slice(items, func(i, j int) bool {
		rankI := urgencyRank(items[i].Urgency)
		rankJ := urgencyRank(items[j].Urgency)
		if rankI != rankJ {
			return rankI < rankJ
		}
		if items[i].Due != items[j].Due {
			return items[i].Due < items[j].Due
		}
		return items[i].Vehicle < items[j].Vehicle
	})

	summary.Total = len(items)
	return maintenance.PMDueResult{
		DaysBefore: daysBefore,
		Summary:    summary,
		Items:      items,
	}, nil
}

func bumpSummary(s *maintenance.PMDueSummary, item maintenance.PMDueItem) {
	switch item.Urgency {
	case maintenance.PMDueUrgencyOverdue:
		s.Overdue++
	case maintenance.PMDueUrgencyDueSoon:
		s.DueSoon++
	}
	if item.Kind == maintenance.PMDueKindScheduleGap {
		s.ScheduleGap++
	}
}

func urgencyRank(u string) int {
	switch u {
	case maintenance.PMDueUrgencyOverdue:
		return 0
	case maintenance.PMDueUrgencyDueSoon:
		return 1
	default:
		return 2
	}
}

func maxUrgency(a, b string) string {
	if urgencyRank(a) <= urgencyRank(b) && a != "" {
		return a
	}
	if b != "" {
		return b
	}
	return a
}

type vehicleMeter struct {
	odometer, engineHours float64
}

func (s *Service) loadVehicleMeters(ctx context.Context, tenantID string, rows []woDueRow) map[string]vehicleMeter {
	keys := make(map[string]struct{})
	for _, wo := range rows {
		if wo.vehicleID != "" {
			keys[wo.vehicleID] = struct{}{}
		}
		if wo.vehicle != "" {
			keys[wo.vehicle] = struct{}{}
		}
	}
	out := make(map[string]vehicleMeter, len(keys))
	for key := range keys {
		var odo, hours float64
		_ = s.Pool.QueryRow(ctx, `
			SELECT COALESCE(
				(vcs.attributes->>'odometer')::float8,
				(vcs.attributes->>'odo')::float8,
				(vcs.attributes->>'totalDistance')::float8,
				0),
				COALESCE(
					(SELECT current_hours FROM construction_assets WHERE tenant_id=$1 AND vehicle_id=$2),
					vcs.engine_hours,
					0)
			FROM vehicles v
			LEFT JOIN vehicle_current_state vcs ON vcs.tenant_id=v.tenant_id AND vcs.vehicle_id=v.id
			WHERE v.tenant_id=$1 AND (v.id=$2 OR v.plate=$2)
			LIMIT 1`, tenantID, key).Scan(&odo, &hours)
		out[key] = vehicleMeter{odometer: odo, engineHours: hours}
	}
	return out
}

func classifyMeterUrgency(wo woDueRow, byID, byPlate vehicleMeter) string {
	m := byID
	if m.odometer == 0 && m.engineHours == 0 {
		m = byPlate
	}
	if wo.engineHoursDue > 0 && m.engineHours > 0 && wo.engineHoursDue <= m.engineHours {
		return maintenance.PMDueUrgencyOverdue
	}
	if wo.odometerDue > 0 && m.odometer > 0 && wo.odometerDue <= m.odometer {
		return maintenance.PMDueUrgencyOverdue
	}
	return ""
}

func (s *Service) queryOpenWorkOrders(ctx context.Context, tenantID string) ([]woDueRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT wo.id, wo.vehicle, COALESCE(wo.vehicle_id, ''), wo.type, wo.priority, wo.due,
		       wo.assignee, wo.status, COALESCE(wo.blocks_dispatch, false),
		       COALESCE(wo.odometer_due, 0), COALESCE(wo.engine_hours_due, 0),
		       COALESCE(wo.template_id, ''), COALESCE(t.name, '')
		FROM work_orders wo
		LEFT JOIN maintenance_templates t ON t.id = wo.template_id AND t.tenant_id = wo.tenant_id
		WHERE wo.tenant_id = $1
		  AND wo.deleted_at IS NULL
		  AND wo.status NOT IN ('completed', 'cancelled', 'done', 'closed')
		ORDER BY wo.due NULLS LAST, wo.vehicle
		LIMIT 500`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]woDueRow, 0)
	for rows.Next() {
		var r woDueRow
		if err := rows.Scan(
			&r.id, &r.vehicle, &r.vehicleID, &r.typ, &r.priority, &r.due,
			&r.assignee, &r.status, &r.blocksDispatch,
			&r.odometerDue, &r.engineHoursDue, &r.templateID, &r.templateName,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) queryHourScheduleGaps(ctx context.Context, tenantID string) ([]scheduleGapRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT s.id, s.vehicle_id, s.template_id, COALESCE(v.plate, ''),
		       COALESCE(t.name, ''), COALESCE(t.service_type, 'Service'),
		       s.next_due_hours,
		       COALESCE(
		         (SELECT current_hours FROM construction_assets ca
		          WHERE ca.tenant_id = s.tenant_id AND ca.vehicle_id = s.vehicle_id),
		         (SELECT engine_hours FROM vehicle_current_state vcs
		          WHERE vcs.tenant_id = s.tenant_id AND vcs.vehicle_id = s.vehicle_id),
		         0),
		       COALESCE(t.interval_hours, 0)
		FROM maintenance_hour_schedules s
		JOIN maintenance_templates t ON t.id = s.template_id AND t.tenant_id = s.tenant_id AND t.active = true
		JOIN vehicles v ON v.id = s.vehicle_id AND v.tenant_id = s.tenant_id
		WHERE s.tenant_id = $1 AND s.active = true AND t.interval_hours > 0
		  AND s.next_due_hours <= COALESCE(
		        (SELECT current_hours FROM construction_assets ca
		         WHERE ca.tenant_id = s.tenant_id AND ca.vehicle_id = s.vehicle_id),
		        (SELECT engine_hours FROM vehicle_current_state vcs
		         WHERE vcs.tenant_id = s.tenant_id AND vcs.vehicle_id = s.vehicle_id),
		        0)
		  AND NOT EXISTS (
		    SELECT 1 FROM work_orders wo
		    WHERE wo.tenant_id = s.tenant_id
		      AND wo.template_id = s.template_id
		      AND wo.deleted_at IS NULL
		      AND wo.status NOT IN ('completed', 'cancelled', 'done', 'closed')
		      AND (wo.vehicle_id = s.vehicle_id OR wo.vehicle = v.plate)
		  )
		ORDER BY s.next_due_hours
		LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]scheduleGapRow, 0)
	for rows.Next() {
		var g scheduleGapRow
		if err := rows.Scan(
			&g.scheduleID, &g.vehicleID, &g.templateID, &g.plate,
			&g.templateName, &g.serviceType, &g.nextDueHours, &g.currentHours, &g.intervalHours,
		); err != nil {
			return nil, err
		}
		if strings.TrimSpace(g.plate) == "" {
			continue
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
