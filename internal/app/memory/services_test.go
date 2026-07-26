package memory_test

import (
	"context"
	"testing"

	"github.com/ostoul/ostoul-api/internal/app/memory"
	"github.com/ostoul/ostoul-api/internal/fleets"
)

func TestFleetService_CreateAndGet(t *testing.T) {
	svc := memory.NewFleetService()
	ctx := context.Background()

	created, err := svc.Create(ctx, "org_atlas", fleets.CreateInput{Name: "North", Region: "MA-CAS"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, "org_atlas", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "North" {
		t.Fatalf("got %q", got.Name)
	}
	if _, err := svc.Get(ctx, "other", created.ID); err == nil {
		t.Fatal("expected tenant isolation")
	}
}
