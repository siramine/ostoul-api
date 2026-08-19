package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type vehicleServiceHistoryRow struct {
	WorkOrderID     string
	VehicleID       string
	Vehicle         string
	ServiceType     string
	Priority        string
	Status          string
	Assignee        string
	Due             string
	TemplateID      string
	ApprovalStatus  string
	BlocksDispatch  bool
	HeaderCost      string
	LineTotalCost   float64
	LineCurrency    string
	OdometerDue     float64
}

func (s *Service) ListVehicleServiceHistory(ctx context.Context, tenantID, vehicleID string) (maintenance.VehicleServiceHistory, error) {
	plate, err := s.vehiclePlate(ctx, tenantID, vehicleID)
	if err != nil {
		return maintenance.VehicleServiceHistory{}, err
	}
	currency := s.tenantCurrency(ctx, tenantID)
	rows, err := s.Pool.Query(ctx, `
		SELECT
			wo.id,
			COALESCE(wo.vehicle_id,''),
			COALESCE(wo.vehicle,''),
			COALESCE(wo.type,''),
			COALESCE(wo.priority,'Medium'),
			COALESCE(wo.status,''),
			COALESCE(wo.assignee,''),
			COALESCE(wo.due,''),
			COALESCE(wo.template_id,''),
			COALESCE(wo.approval_status,''),
			COALESCE(wo.blocks_dispatch,false),
			COALESCE(wo.cost,''),
			COALESCE(lines.total_cost,0),
			COALESCE(lines.currency,''),
			COALESCE(wo.odometer_due,0)
		FROM work_orders wo
		LEFT JOIN (
			SELECT
				work_order_id,
				COALESCE(SUM(quantity * unit_cost), 0) AS total_cost,
				COALESCE(MAX(NULLIF(currency,'')), '') AS currency
			FROM work_order_lines
			WHERE tenant_id=$1
			GROUP BY work_order_id
		) lines ON lines.work_order_id = wo.id
		WHERE wo.tenant_id=$1
		  AND wo.deleted_at IS NULL
		  AND (
			COALESCE(wo.vehicle_id,'') = $2
			OR (COALESCE(wo.vehicle_id,'') = '' AND lower(COALESCE(wo.vehicle,'')) = lower($3))
		  )
		  AND (
			wo.status = 'completed'
			OR wo.status = 'in-progress'
			OR COALESCE(wo.blocks_dispatch,false) = true
		  )
		ORDER BY
			CASE
				WHEN wo.status = 'in-progress' THEN 0
				WHEN COALESCE(wo.blocks_dispatch,false) = true AND wo.status <> 'completed' THEN 1
				ELSE 2
			END,
			wo.due DESC,
			wo.id DESC
	`, tenantID, vehicleID, plate)
	if err != nil {
		return maintenance.VehicleServiceHistory{}, err
	}
	defer rows.Close()

	out := maintenance.VehicleServiceHistory{
		VehicleID: vehicleID,
		Vehicle:   plate,
		Summary: maintenance.VehicleServiceHistorySummary{
			BlockingStatus: "clear",
			Currency:       currency,
		},
		Items: []maintenance.VehicleServiceHistoryItem{},
	}

	completedIdx := make([]int, 0)
	for rows.Next() {
		var row vehicleServiceHistoryRow
		if err := rows.Scan(
			&row.WorkOrderID,
			&row.VehicleID,
			&row.Vehicle,
			&row.ServiceType,
			&row.Priority,
			&row.Status,
			&row.Assignee,
			&row.Due,
			&row.TemplateID,
			&row.ApprovalStatus,
			&row.BlocksDispatch,
			&row.HeaderCost,
			&row.LineTotalCost,
			&row.LineCurrency,
			&row.OdometerDue,
		); err != nil {
			return maintenance.VehicleServiceHistory{}, err
		}
		totalCost := row.LineTotalCost
		if totalCost <= 0 {
			totalCost = parseMoney(row.HeaderCost)
		}
		itemCurrency := strings.TrimSpace(row.LineCurrency)
		if itemCurrency == "" {
			itemCurrency = currency
		}
		item := maintenance.VehicleServiceHistoryItem{
			WorkOrderID:    row.WorkOrderID,
			VehicleID:      firstNonEmpty(row.VehicleID, vehicleID),
			Vehicle:        firstNonEmpty(row.Vehicle, plate),
			ServiceType:    row.ServiceType,
			Priority:       row.Priority,
			Status:         row.Status,
			Assignee:       row.Assignee,
			Due:            row.Due,
			TemplateID:     row.TemplateID,
			ApprovalStatus: row.ApprovalStatus,
			BlocksDispatch: row.BlocksDispatch,
			TotalCost:      fmt.Sprintf("%.2f", totalCost),
			Currency:       itemCurrency,
			OdometerDue:    row.OdometerDue,
		}
		if row.BlocksDispatch {
			item.DowntimeStartHint = row.Due
			if maintenance.WorkOrderOpen(row.Status) {
				item.BlockingStatus = "active"
				out.Summary.BlockingOpenCount++
				out.Summary.BlockingStatus = "blocked"
			} else {
				item.BlockingStatus = "resolved"
				item.DowntimeEndHint = row.Due
			}
		}
		switch row.Status {
		case "completed":
			out.Summary.CompletedCount++
			if out.Summary.LastCompletedDue == "" {
				out.Summary.LastCompletedDue = row.Due
				out.Summary.LastCompletedWOID = row.WorkOrderID
			}
			completedIdx = append(completedIdx, len(out.Items))
		case "in-progress":
			out.Summary.InProgressCount++
		}
		out.Summary.TotalCost = fmt.Sprintf("%.2f", parseMoney(out.Summary.TotalCost)+totalCost)
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return maintenance.VehicleServiceHistory{}, err
	}
	for i := 0; i+1 < len(completedIdx); i++ {
		curr := &out.Items[completedIdx[i]]
		prev := &out.Items[completedIdx[i+1]]
		if curr.OdometerDue > 0 && prev.OdometerDue > 0 && curr.OdometerDue > prev.OdometerDue {
			delta := curr.OdometerDue - prev.OdometerDue
			if delta > 0 {
				curr.CostPerKmDeltaKm = delta
				curr.CostPerKm = fmt.Sprintf("%.2f", parseMoney(curr.TotalCost)/delta)
			}
		}
	}
	return out, nil
}

func (s *Service) vehiclePlate(ctx context.Context, tenantID, vehicleID string) (string, error) {
	var plate string
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(plate,'')
		FROM vehicles
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL
	`, vehicleID, tenantID).Scan(&plate)
	if err == nil {
		return plate, nil
	}
	if err != pgx.ErrNoRows {
		return "", err
	}
	return "", apperr.NotFound("vehicle")
}

func (s *Service) tenantCurrency(ctx context.Context, tenantID string) string {
	var currency string
	if err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(NULLIF(currency,''), 'MAD')
		FROM tenants
		WHERE id=$1
	`, tenantID).Scan(&currency); err != nil || strings.TrimSpace(currency) == "" {
		return "MAD"
	}
	return currency
}

func parseMoney(raw string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0
	}
	return n
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
