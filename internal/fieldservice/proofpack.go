package fieldservice

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// BuildProofPackArchive builds a ZIP with summary.json, summary.pdf, and POD blobs.
func BuildProofPackArchive(meta ProofPackMeta, blobs map[string][]byte) (ProofPack, error) {
	if meta.GeneratedAt.IsZero() {
		meta.GeneratedAt = time.Now().UTC()
	}
	if meta.PODs == nil {
		meta.PODs = []PODEvidence{}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	manifest, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return ProofPack{}, err
	}
	if err := writeZipFile(zw, "summary.json", manifest); err != nil {
		_ = zw.Close()
		return ProofPack{}, err
	}
	pdf := BuildProofPackPDF(meta)
	if err := writeZipFile(zw, "summary.pdf", pdf); err != nil {
		_ = zw.Close()
		return ProofPack{}, err
	}
	for name, data := range blobs {
		name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "/")
		if name == "" || strings.Contains(name, "..") {
			continue
		}
		if err := writeZipFile(zw, name, data); err != nil {
			_ = zw.Close()
			return ProofPack{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return ProofPack{}, err
	}

	jobPart := meta.JobID
	if jobPart == "" {
		jobPart = "job"
	}
	return ProofPack{
		Filename:    fmt.Sprintf("proof-pack-%s.zip", sanitizeFilename(jobPart)),
		ContentType: "application/zip",
		Body:        buf.Bytes(),
	}, nil
}

func writeZipFile(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func sanitizeFilename(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, s)
	s = strings.Trim(s, "-")
	if s == "" {
		return "job"
	}
	if len(s) > 64 {
		return s[:64]
	}
	return s
}

// BlobPathForPOD builds a stable zip path for a POD photo or signature.
func BlobPathForPOD(podID, kind, objectKey string) string {
	ext := guessExt(objectKey, kind)
	return path.Join("pods", sanitizeFilename(podID), kind+ext)
}

func guessExt(objectKey, kind string) string {
	base := path.Base(strings.ReplaceAll(objectKey, "\\", "/"))
	if i := strings.LastIndex(base, "."); i >= 0 && i < len(base)-1 {
		ext := strings.ToLower(base[i:])
		switch ext {
		case ".jpg", ".jpeg", ".png", ".webp", ".gif":
			return ext
		}
	}
	if kind == "signature" {
		return ".png"
	}
	return ".jpg"
}

// BuildProofPackPDF returns a minimal single-page PDF summarizing the proof pack.
func BuildProofPackPDF(meta ProofPackMeta) []byte {
	var b strings.Builder
	b.WriteString("Field service proof pack\n")
	b.WriteString("========================\n\n")
	if meta.TenantName != "" {
		b.WriteString("Org: " + meta.TenantName + "\n")
	}
	if meta.ReportHeader != "" {
		b.WriteString(meta.ReportHeader + "\n")
	}
	b.WriteString(fmt.Sprintf("Job: %s\n", meta.JobID))
	if meta.Reference != "" {
		b.WriteString("Reference: " + meta.Reference + "\n")
	}
	if meta.CustomerName != "" {
		b.WriteString("Customer: " + meta.CustomerName + "\n")
	}
	if meta.CustomerRef != "" {
		b.WriteString("Customer ref: " + meta.CustomerRef + "\n")
	}
	b.WriteString("Status: " + meta.Status + "\n")
	if meta.Priority != "" {
		b.WriteString("Priority: " + meta.Priority + "\n")
	}
	b.WriteString("Generated: " + meta.GeneratedAt.UTC().Format(time.RFC3339) + "\n\n")
	b.WriteString(fmt.Sprintf("POD count: %d\n", len(meta.PODs)))
	for i, p := range meta.PODs {
		b.WriteString(fmt.Sprintf("\n[%d] POD %s\n", i+1, p.ID))
		b.WriteString("  Stop: " + p.StopID + "\n")
		if p.SignedBy != "" {
			b.WriteString("  Signed by: " + p.SignedBy + "\n")
		}
		b.WriteString("  Captured: " + p.CapturedAt.UTC().Format(time.RFC3339) + "\n")
		b.WriteString(fmt.Sprintf("  Photo: %v  Signature: %v\n", p.HasPhoto, p.HasSignature))
		if p.Notes != "" {
			b.WriteString("  Notes: " + p.Notes + "\n")
		}
	}
	if meta.ReportFooter != "" {
		b.WriteString("\n" + meta.ReportFooter + "\n")
	}
	return simpleTextPDF(b.String())
}

// simpleTextPDF builds a tiny PDF with Helvetica text (no external deps).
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
	// Keep PDF ASCII-ish for Helvetica.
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
