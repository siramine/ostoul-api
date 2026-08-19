package postgres

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/reports"
)

// HubSummary assembles a cross-domain rollup using executive snapshot math.
func (s *Service) HubSummary(ctx context.Context, tenantID string, from, to time.Time, opts reports.HubSummaryOpts) (reports.HubSummary, error) {
	snap, err := s.buildSnapshot(ctx, tenantID, from, to)
	if err != nil {
		return reports.HubSummary{}, err
	}
	currency := s.tenantCurrency(ctx, tenantID)
	var maint *reports.HubMaintenanceSummary
	if opts.IncludeMaintenance {
		m, err := s.maintenanceCostForPeriod(ctx, tenantID, from, to)
		if err != nil {
			return reports.HubSummary{}, err
		}
		maint = &m
	}
	return reports.SummaryFromSnapshot(snap, currency, opts, maint), nil
}

func (s *Service) tenantCurrency(ctx context.Context, tenantID string) string {
	var cur string
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(currency,''), 'MAD') FROM tenants WHERE id=$1`, tenantID).Scan(&cur)
	if cur == "" {
		return "MAD"
	}
	return cur
}

func (s *Service) maintenanceCostForPeriod(ctx context.Context, tenantID string, from, to time.Time) (reports.HubMaintenanceSummary, error) {
	var out reports.HubMaintenanceSummary
	err := s.Pool.QueryRow(ctx, `
		WITH line_totals AS (
			SELECT
				work_order_id,
				COALESCE(SUM(CASE WHEN kind='parts' THEN quantity * unit_cost ELSE 0 END), 0) AS parts_total,
				COALESCE(SUM(CASE WHEN kind='labour' THEN quantity * unit_cost ELSE 0 END), 0) AS labour_total
			FROM work_order_lines
			WHERE tenant_id=$1
			GROUP BY work_order_id
		)
		SELECT
			COALESCE(SUM(
				CASE
					WHEN COALESCE(lt.parts_total, 0) > 0 OR COALESCE(lt.labour_total, 0) > 0 THEN COALESCE(lt.parts_total, 0)
					ELSE COALESCE(NULLIF(wo.cost,''), '0')::double precision
				END
			), 0) AS parts_total,
			COALESCE(SUM(COALESCE(lt.labour_total, 0)), 0) AS labour_total,
			COALESCE(SUM(
				CASE
					WHEN COALESCE(lt.parts_total, 0) > 0 OR COALESCE(lt.labour_total, 0) > 0 THEN COALESCE(lt.parts_total, 0) + COALESCE(lt.labour_total, 0)
					ELSE COALESCE(NULLIF(wo.cost,''), '0')::double precision
				END
			), 0) AS total_cost,
			COUNT(*)::int AS work_order_count
		FROM work_orders wo
		LEFT JOIN line_totals lt ON lt.work_order_id = wo.id
		WHERE wo.tenant_id=$1
		  AND wo.deleted_at IS NULL
		  AND wo.status='completed'
		  AND wo.due ~ '^\d{4}-\d{2}-\d{2}$'
		  AND to_date(wo.due, 'YYYY-MM-DD') >= $2::date
		  AND to_date(wo.due, 'YYYY-MM-DD') < $3::date`,
		tenantID, from.UTC(), to.UTC()).Scan(&out.PartsMad, &out.LabourMad, &out.TotalMad, &out.WorkOrderCount)
	return out, err
}
