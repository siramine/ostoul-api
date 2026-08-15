package fieldservice

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"
)

func TestCustomerTrackingDefaults(t *testing.T) {
	in := CustomerTrackingDefaults("WO-9", "R1")
	if in.ShowPOD == nil || !*in.ShowPOD {
		t.Fatal("showPod default")
	}
	if in.ShowVehicleApprox == nil || !*in.ShowVehicleApprox {
		t.Fatal("showVehicleApprox default")
	}
	if in.Label != "Field service · WO-9" {
		t.Fatalf("label %q", in.Label)
	}
	in2 := CustomerTrackingDefaults("", "R1")
	if in2.Label != "Field service · R1" {
		t.Fatalf("label %q", in2.Label)
	}
}

func TestBuildProofPackArchive(t *testing.T) {
	meta := ProofPackMeta{
		JobID: "job_1", Reference: "R1", CustomerName: "Acme", Status: "completed",
		GeneratedAt: time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC),
		PODs: []PODEvidence{{
			ID: "pod_1", StopID: "stop_1", SignedBy: "Pat", HasPhoto: true, CapturedAt: time.Date(2026, 8, 15, 11, 0, 0, 0, time.UTC),
		}},
	}
	pack, err := BuildProofPackArchive(meta, map[string][]byte{
		"pods/pod_1/photo.jpg": []byte("fake-photo"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if pack.ContentType != "application/zip" || !bytes.HasPrefix(pack.Body, []byte("PK")) {
		t.Fatalf("want zip, got ctype=%s len=%d", pack.ContentType, len(pack.Body))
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

func TestBuildProofPackPDF(t *testing.T) {
	pdf := BuildProofPackPDF(ProofPackMeta{JobID: "job_1", Reference: "R1", Status: "completed"})
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("not a pdf: %q", pdf[:min(20, len(pdf))])
	}
}
