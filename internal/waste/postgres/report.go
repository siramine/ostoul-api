package postgres

import (
	"context"
	"strings"

	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (s *Service) CompletionReport(ctx context.Context, tenantID string, opts waste.CompletionReportOpts) (waste.CompletionReport, error) {
	contractID := strings.TrimSpace(opts.ContractID)
	if contractID == "" {
		return waste.CompletionReport{}, apperr.Validation("contractId required", apperr.FieldIssue{Field: "contractId", Issue: "required"})
	}
	fromDay, fromStr, err := parseRunDate(opts.From)
	if err != nil {
		return waste.CompletionReport{}, apperr.Validation("invalid from", apperr.FieldIssue{Field: "from", Issue: "invalid"})
	}
	toDay, toStr, err := parseRunDate(opts.To)
	if err != nil {
		return waste.CompletionReport{}, apperr.Validation("invalid to", apperr.FieldIssue{Field: "to", Issue: "invalid"})
	}
	if toDay.Before(fromDay) {
		return waste.CompletionReport{}, apperr.Validation("to must be on or after from", apperr.FieldIssue{Field: "to", Issue: "invalid"})
	}

	c, err := s.GetContract(ctx, tenantID, contractID)
	if err != nil {
		return waste.CompletionReport{}, err
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT r.id, to_char(r.run_date, 'YYYY-MM-DD'), r.route_id, COALESCE(rt.name, ''),
		       rs.stop_id, rs.name, rs.seq, rs.status, COALESCE(rs.verify_method, ''),
		       COALESCE((
		         SELECT e.evidence_object_key FROM waste_stop_events e
		         WHERE e.tenant_id=rs.tenant_id AND e.run_id=rs.run_id AND e.stop_id=rs.stop_id
		           AND e.event_type=$5 AND e.evidence_object_key <> ''
		         ORDER BY e.created_at DESC LIMIT 1
		       ), ''),
		       COALESCE(m.reason, '')
		FROM waste_runs r
		INNER JOIN waste_routes rt ON rt.id = r.route_id AND rt.tenant_id = r.tenant_id
		INNER JOIN waste_run_stops rs ON rs.run_id = r.id AND rs.tenant_id = r.tenant_id
		LEFT JOIN waste_misses m ON m.tenant_id = r.tenant_id AND m.run_id = r.id AND m.stop_id = rs.stop_id
		WHERE r.tenant_id=$1
		  AND rt.contract_id=$2
		  AND r.run_date BETWEEN $3::date AND $4::date
		  AND r.status <> $6
		ORDER BY r.run_date ASC, rt.name ASC, rs.seq ASC, rs.name ASC`,
		tenantID, contractID, fromDay, toDay, waste.EventServiced, waste.RunCancelled,
	)
	if err != nil {
		return waste.CompletionReport{}, err
	}
	defer rows.Close()

	out := waste.CompletionReport{
		ContractID:   c.ID,
		ContractName: c.Name,
		Municipality: c.Municipality,
		From:         fromStr,
		To:           toStr,
		Items:        make([]waste.CompletionReportRow, 0),
	}
	runSeen := map[string]struct{}{}
	for rows.Next() {
		var row waste.CompletionReportRow
		if err := rows.Scan(
			&row.RunID, &row.RunDate, &row.RouteID, &row.RouteName,
			&row.StopID, &row.StopName, &row.Seq, &row.Status, &row.VerifyMethod,
			&row.EvidenceObjectKey, &row.MissReason,
		); err != nil {
			return waste.CompletionReport{}, err
		}
		if row.MissReason != "" && row.Status == waste.StopPending {
			row.Status = "missed"
		}
		out.Items = append(out.Items, row)
		out.StopsTotal++
		if _, ok := runSeen[row.RunID]; !ok {
			runSeen[row.RunID] = struct{}{}
			out.Runs++
		}
		switch row.Status {
		case waste.StopServiced:
			out.Serviced++
			if row.EvidenceObjectKey != "" {
				out.WithEvidence++
			}
		case waste.StopSkipped:
			out.Skipped++
		case "missed":
			out.Missed++
		default:
			out.Pending++
		}
	}
	if err := rows.Err(); err != nil {
		return waste.CompletionReport{}, err
	}
	return out, nil
}
