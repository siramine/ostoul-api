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

// BuildProofPackArchive builds a ZIP with summary.json, optional summary.pdf, and POD blobs.
func BuildProofPackArchive(meta ProofPackMeta, blobs map[string][]byte, tmpl ProofPackTemplate) (ProofPack, error) {
	if meta.GeneratedAt.IsZero() {
		meta.GeneratedAt = time.Now().UTC()
	}
	if meta.PODs == nil {
		meta.PODs = []PODEvidence{}
	}
	meta = ApplyTemplateToMeta(meta, tmpl)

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
	if tmpl.IncludeSummaryPdf {
		pdf := BuildProofPackPDF(meta, tmpl)
		if err := writeZipFile(zw, "summary.pdf", pdf); err != nil {
			_ = zw.Close()
			return ProofPack{}, err
		}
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

// ApplyTemplateToMeta clears omitted fields per template include flags.
func ApplyTemplateToMeta(meta ProofPackMeta, tmpl ProofPackTemplate) ProofPackMeta {
	if meta.Locale == "" {
		meta.Locale = tmpl.Locale
	}
	if tmpl.ID != "" {
		meta.TemplateID = tmpl.ID
	}
	if !tmpl.IncludeBranding {
		meta.TenantName = ""
		meta.ReportHeader = ""
		meta.ReportFooter = ""
	}
	if !tmpl.IncludeCustomer {
		meta.CustomerName = ""
		meta.CustomerRef = ""
	}
	if !tmpl.IncludeReference {
		meta.Reference = ""
	}
	if !tmpl.IncludePriority {
		meta.Priority = ""
	}
	pods := make([]PODEvidence, 0, len(meta.PODs))
	for _, p := range meta.PODs {
		if !tmpl.IncludePodNotes {
			p.Notes = ""
		}
		if !tmpl.IncludePodGeo {
			p.Lat = 0
			p.Lng = 0
		}
		pods = append(pods, p)
	}
	meta.PODs = pods
	return meta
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

type pdfLabels struct {
	Title, Org, Job, Reference, Customer, CustomerRef, Status, Priority, Generated, PODCount, Stop, SignedBy, Captured, Photo, Signature, Notes string
}

func labelsForLocale(locale string) pdfLabels {
	switch strings.ToLower(strings.TrimSpace(locale)) {
	case "fr":
		return pdfLabels{
			Title: "Pack de preuve service terrain", Org: "Org", Job: "Mission", Reference: "Reference",
			Customer: "Client", CustomerRef: "Ref client", Status: "Statut", Priority: "Priorite",
			Generated: "Genere", PODCount: "Nombre de POD", Stop: "Arret", SignedBy: "Signe par",
			Captured: "Capture", Photo: "Photo", Signature: "Signature", Notes: "Notes",
		}
	case "ar":
		// ASCII-safe labels (Helvetica PDF); UI still i18n elsewhere.
		return pdfLabels{
			Title: "Field service proof pack", Org: "Org", Job: "Job", Reference: "Reference",
			Customer: "Customer", CustomerRef: "Customer ref", Status: "Status", Priority: "Priority",
			Generated: "Generated", PODCount: "POD count", Stop: "Stop", SignedBy: "Signed by",
			Captured: "Captured", Photo: "Photo", Signature: "Signature", Notes: "Notes",
		}
	default:
		return pdfLabels{
			Title: "Field service proof pack", Org: "Org", Job: "Job", Reference: "Reference",
			Customer: "Customer", CustomerRef: "Customer ref", Status: "Status", Priority: "Priority",
			Generated: "Generated", PODCount: "POD count", Stop: "Stop", SignedBy: "Signed by",
			Captured: "Captured", Photo: "Photo", Signature: "Signature", Notes: "Notes",
		}
	}
}

// BuildProofPackPDF returns a minimal single-page PDF summarizing the proof pack.
func BuildProofPackPDF(meta ProofPackMeta, tmpl ProofPackTemplate) []byte {
	L := labelsForLocale(meta.Locale)
	if meta.Locale == "" {
		L = labelsForLocale(tmpl.Locale)
	}
	var b strings.Builder
	b.WriteString(L.Title + "\n")
	b.WriteString("========================\n\n")
	if meta.TenantName != "" {
		b.WriteString(L.Org + ": " + meta.TenantName + "\n")
	}
	if meta.ReportHeader != "" {
		b.WriteString(meta.ReportHeader + "\n")
	}
	b.WriteString(fmt.Sprintf("%s: %s\n", L.Job, meta.JobID))
	if meta.Reference != "" {
		b.WriteString(L.Reference + ": " + meta.Reference + "\n")
	}
	if meta.CustomerName != "" {
		b.WriteString(L.Customer + ": " + meta.CustomerName + "\n")
	}
	if meta.CustomerRef != "" {
		b.WriteString(L.CustomerRef + ": " + meta.CustomerRef + "\n")
	}
	b.WriteString(L.Status + ": " + meta.Status + "\n")
	if meta.Priority != "" {
		b.WriteString(L.Priority + ": " + meta.Priority + "\n")
	}
	b.WriteString(L.Generated + ": " + meta.GeneratedAt.UTC().Format(time.RFC3339) + "\n\n")
	b.WriteString(fmt.Sprintf("%s: %d\n", L.PODCount, len(meta.PODs)))
	for i, p := range meta.PODs {
		b.WriteString(fmt.Sprintf("\n[%d] POD %s\n", i+1, p.ID))
		b.WriteString("  " + L.Stop + ": " + p.StopID + "\n")
		if p.SignedBy != "" {
			b.WriteString("  " + L.SignedBy + ": " + p.SignedBy + "\n")
		}
		b.WriteString("  " + L.Captured + ": " + p.CapturedAt.UTC().Format(time.RFC3339) + "\n")
		b.WriteString(fmt.Sprintf("  %s: %v  %s: %v\n", L.Photo, p.HasPhoto, L.Signature, p.HasSignature))
		if p.Notes != "" {
			b.WriteString("  " + L.Notes + ": " + p.Notes + "\n")
		}
		if tmpl.IncludePodGeo && (p.Lat != 0 || p.Lng != 0) {
			b.WriteString(fmt.Sprintf("  Geo: %.5f, %.5f\n", p.Lat, p.Lng))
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
