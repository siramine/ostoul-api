package compliancefiling_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/compliancefiling"
)

func TestNormalizeCreate(t *testing.T) {
	in, err := compliancefiling.NormalizeCreate(compliancefiling.CreateInput{
		PeriodStart: "2026-01-01",
		PeriodEnd:   "2026-03-31",
		Notes:       "  Q1  ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if in.Notes != "Q1" || in.PeriodStart != "2026-01-01" {
		t.Fatalf("unexpected %+v", in)
	}
	_, err = compliancefiling.NormalizeCreate(compliancefiling.CreateInput{
		PeriodStart: "2026-03-31",
		PeriodEnd:   "2026-01-01",
	})
	if err == nil {
		t.Fatal("expected ordering error")
	}
}

func TestStatusGuards(t *testing.T) {
	if !compliancefiling.CanPackage(compliancefiling.StatusDraft) {
		t.Fatal("draft should package")
	}
	if compliancefiling.CanSubmit(compliancefiling.StatusDraft) {
		t.Fatal("draft should not submit")
	}
	if !compliancefiling.CanSubmit(compliancefiling.StatusPackaged) {
		t.Fatal("packaged should submit")
	}
	if !compliancefiling.CanArchive(compliancefiling.StatusSubmitted) {
		t.Fatal("submitted should archive")
	}
	if compliancefiling.CanArchive(compliancefiling.StatusDraft) {
		t.Fatal("draft should not archive")
	}
}
