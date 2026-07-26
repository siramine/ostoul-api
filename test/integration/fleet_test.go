//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/fleets"
	fleetspg "github.com/ostoul/ostoul-api/internal/fleets/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
)

func TestFleetPersist(t *testing.T) {
	url := os.Getenv("OSTOUL_DATABASE_URL")
	if url == "" {
		t.Skip("OSTOUL_DATABASE_URL not set")
	}
	ctx := context.Background()
	dir := os.Getenv("OSTOUL_MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}
	if err := migrate.Up(url, dir); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	svc := &fleetspg.FleetService{Repo: &fleetspg.FleetRepo{Pool: pool}}
	f, err := svc.Create(ctx, "org_atlas", fleets.CreateInput{Name: "IT Fleet", Region: "test"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, "org_atlas", f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "IT Fleet" {
		t.Fatalf("got %q", got.Name)
	}
	_ = time.Now()
}
