package waste

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"
)

// BuildCompletionPDF returns a minimal single-page PDF summarizing a completion report.
func BuildCompletionPDF(report CompletionReport) []byte {
	var b strings.Builder
	b.WriteString("Waste contract completion\n")
	b.WriteString("=========================\n\n")
	b.WriteString(fmt.Sprintf("Contract: %s (%s)\n", report.ContractName, report.ContractID))
	if report.Municipality != "" {
		b.WriteString("Municipality: " + report.Municipality + "\n")
	}
	b.WriteString(fmt.Sprintf("Period: %s to %s\n", report.From, report.To))
	b.WriteString("Generated: " + time.Now().UTC().Format(time.RFC3339) + "\n\n")
	b.WriteString(fmt.Sprintf("Runs: %d\n", report.Runs))
	b.WriteString(fmt.Sprintf("Stops: %d  Serviced: %d  Skipped: %d  Missed: %d  Pending: %d\n",
		report.StopsTotal, report.Serviced, report.Skipped, report.Missed, report.Pending))
	b.WriteString(fmt.Sprintf("With evidence: %d\n\n", report.WithEvidence))

	limit := len(report.Items)
	if limit > 30 {
		limit = 30
	}
	for i := 0; i < limit; i++ {
		row := report.Items[i]
		b.WriteString(fmt.Sprintf("[%d] %s %s · %s · %s",
			i+1, row.RunDate, row.RouteName, row.StopName, row.Status))
		if row.EvidenceObjectKey != "" {
			b.WriteString(" · evidence")
		}
		if row.MissReason != "" {
			b.WriteString(" · " + row.MissReason)
		}
		b.WriteString("\n")
	}
	if len(report.Items) > limit {
		b.WriteString(fmt.Sprintf("… %d more rows (see CSV)\n", len(report.Items)-limit))
	}
	return simpleTextPDF(b.String())
}

func simpleTextPDF(text string) []byte {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	const maxLines = 48
	if len(lines) > maxLines {
		lines = append(lines[:maxLines-1], "…")
	}
	var content strings.Builder
	content.WriteString("BT /F1 10 Tf 50 780 Td 12 TL\n")
	for i, line := range lines {
		esc := pdfEscape(line)
		if i == 0 {
			content.WriteString("(" + esc + ") Tj\n")
		} else {
			content.WriteString("T* (" + esc + ") Tj\n")
		}
	}
	content.WriteString("ET\n")
	stream := content.String()

	var out bytes.Buffer
	write := func(s string) { _, _ = io.WriteString(&out, s) }
	offsets := make([]int, 0, 6)
	write("%PDF-1.4\n")
	offsets = append(offsets, out.Len())
	write("1 0 obj<< /Type /Catalog /Pages 2 0 R >>endobj\n")
	offsets = append(offsets, out.Len())
	write("2 0 obj<< /Type /Pages /Kids [3 0 R] /Count 1 >>endobj\n")
	offsets = append(offsets, out.Len())
	write("3 0 obj<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources<< /Font<< /F1 5 0 R >> >> >>endobj\n")
	offsets = append(offsets, out.Len())
	write(fmt.Sprintf("4 0 obj<< /Length %d >>stream\n%s\nendstream\nendobj\n", len(stream), stream))
	offsets = append(offsets, out.Len())
	write("5 0 obj<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>endobj\n")
	xref := out.Len()
	write(fmt.Sprintf("xref\n0 %d\n", len(offsets)+1))
	write("0000000000 65535 f \n")
	for _, off := range offsets {
		write(fmt.Sprintf("%010d 00000 n \n", off))
	}
	write(fmt.Sprintf("trailer<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref))
	return out.Bytes()
}

func pdfEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "(", "\\(")
	s = strings.ReplaceAll(s, ")", "\\)")
	var b strings.Builder
	for _, r := range s {
		if r < 32 || r > 126 {
			b.WriteByte('?')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
