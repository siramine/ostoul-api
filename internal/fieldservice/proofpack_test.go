package fieldservice

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"
)

func TestBuildProofPackArchive(t *testing.T) {
	meta := ProofPackMeta{
		JobID: "job_1", Reference: "R1", Status: "completed",
		GeneratedAt: time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC),
		PODs: []PODEvidence{{ID: "pod_1", StopID: "st_1", Notes: "ok", HasPhoto: true}},
	}
	pack, err := BuildProofPackArchive(meta, map[string][]byte{
		"pods/pod_1/photo.jpg": []byte("img"),
	}, LegacyProofPackTemplate())
	if err != nil {
		t.Fatal(err)
	}
	if pack.ContentType != "application/zip" {
		t.Fatalf("ct %s", pack.ContentType)
	}
	zr, err := zip.NewReader(bytes.NewReader(pack.Body), int64(len(pack.Body)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"summary.json", "summary.pdf", "pods/pod_1/photo.jpg"} {
		if !names[want] {
			t.Fatalf("missing %s in %v", want, names)
		}
	}
}

func TestBuildProofPackArchiveOmitsPDF(t *testing.T) {
	tmpl := LegacyProofPackTemplate()
	tmpl.IncludeSummaryPdf = false
	pack, err := BuildProofPackArchive(ProofPackMeta{JobID: "job_1", Status: "completed"}, nil, tmpl)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pack.Body), int64(len(pack.Body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "summary.pdf" {
			t.Fatal("expected no summary.pdf")
		}
	}
}

func TestBuildProofPackPDF(t *testing.T) {
	pdf := BuildProofPackPDF(ProofPackMeta{JobID: "job_1", Reference: "R1", Status: "completed", Locale: "fr"}, LegacyProofPackTemplate())
	if len(pdf) < 50 || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("bad pdf %d", len(pdf))
	}
}

func TestApplyTemplateToMeta(t *testing.T) {
	tmpl := ProofPackTemplate{IncludeCustomer: false, IncludePriority: false, IncludePodNotes: false, Locale: "en"}
	meta := ApplyTemplateToMeta(ProofPackMeta{
		CustomerName: "A", Priority: "high",
		PODs: []PODEvidence{{Notes: "n", Lat: 1, Lng: 2}},
	}, tmpl)
	if meta.CustomerName != "" || meta.Priority != "" || meta.PODs[0].Notes != "" {
		t.Fatalf("%+v", meta)
	}
}
