package postgres

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/maintenance"
)

// MonthlyCostRollup returns completed maintenance costs bucketed by due month.
func (s *Service) MonthlyCostRollup(ctx context.Context, tenantID string, from, to time.Time) (maintenance.CostMonthlyRollup, error) {
	currency := s.tenantCurrency(ctx, tenantID)
	out := maintenance.CostMonthlyRollup{
		Currency: currency,
		Items:    []maintenance.CostMonth{},
	}
	rows, err := s.Pool.Query(ctx, `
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
			to_char(date_trunc('month', to_date(wo.due, 'YYYY-MM-DD')), 'YYYY-MM') AS month,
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
		  AND to_date(wo.due, 'YYYY-MM-DD') < $3::date
		GROUP BY 1
		ORDER BY 1 DESC
	`, tenantID, from.UTC(), to.UTC())
	if err != nil {
		return maintenance.CostMonthlyRollup{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item maintenance.CostMonth
		if err := rows.Scan(&item.Month, &item.PartsMAD, &item.LabourMAD, &item.TotalMAD, &item.WorkOrderCount); err != nil {
			return maintenance.CostMonthlyRollup{}, err
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return maintenance.CostMonthlyRollup{}, err
	}
	return out, nil
}
