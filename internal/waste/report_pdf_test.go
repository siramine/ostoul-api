package waste

import "testing"

func TestBuildCompletionPDF(t *testing.T) {
	pdf := BuildCompletionPDF(CompletionReport{
		ContractID: "wct_1", ContractName: "City A", Municipality: "City A",
		From: "2026-08-01", To: "2026-08-15",
		Runs: 1, StopsTotal: 2, Serviced: 1, Missed: 1, WithEvidence: 1,
		Items: []CompletionReportRow{
			{RunDate: "2026-08-15", RouteName: "R1", StopName: "Bin 1", Status: StopServiced, EvidenceObjectKey: "k"},
			{RunDate: "2026-08-15", RouteName: "R1", StopName: "Bin 2", Status: "missed", MissReason: MissReasonPendingAtComplete},
		},
	})
	if len(pdf) < 4 || string(pdf[:4]) != "%PDF" {
		t.Fatalf("expected PDF magic, got %q", string(pdf[:min(8, len(pdf))]))
	}
}
