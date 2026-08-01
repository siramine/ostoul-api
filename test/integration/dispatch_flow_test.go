//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/dispatch"
	dispatchpg "github.com/ostoul/ostoul-api/internal/dispatch/postgres"
	dispatchworker "github.com/ostoul/ostoul-api/internal/dispatch/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/migrate"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func TestDispatchCreateAssignPODComplete(t *testing.T) {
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

	tenantID := "org_atlas"
	var vehicleID, driverID string
	err = pool.QueryRow(ctx, `
		SELECT id FROM vehicles WHERE tenant_id=$1 ORDER BY plate LIMIT 1`, tenantID).Scan(&vehicleID)
	if err != nil || vehicleID == "" {
		t.Skip("no seed vehicle")
	}
	err = pool.QueryRow(ctx, `
		SELECT id FROM drivers WHERE tenant_id=$1 ORDER BY name LIMIT 1`, tenantID).Scan(&driverID)
	if err != nil || driverID == "" {
		t.Skip("no seed driver")
	}

	svc := &dispatchpg.Service{Repo: &dispatchpg.JobRepo{Pool: pool}}
	job, err := svc.CreateJob(ctx, tenantID, dispatch.CreateJobInput{
		Reference:    "IT-POD-" + ids.New("ref")[4:10],
		CustomerName: "Integration Customer",
		Priority:     "High",
		CreatedBy:    "integration",
		Stops: []dispatch.StopInput{
			{Kind: dispatch.StopPickup, Address: "Depot", Lat: 33.57, Lng: -7.59},
			{Kind: dispatch.StopDelivery, Address: "Store", Lat: 33.56, Lng: -7.64},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(job.Stops) != 2 {
		t.Fatalf("want 2 stops got %d", len(job.Stops))
	}
	pickup, delivery := job.Stops[0], job.Stops[1]

	job, blockers, err := svc.AssignJob(ctx, tenantID, job.ID, vehicleID, driverID, "integration")
	if err != nil {
		t.Fatalf("assign: %v blockers=%v", err, blockers)
	}
	if job.Status != dispatch.StatusAssigned {
		t.Fatalf("status=%s", job.Status)
	}

	if _, err := svc.ArriveStop(ctx, tenantID, job.ID, pickup.ID, "integration"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteStop(ctx, tenantID, job.ID, pickup.ID, "integration"); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CompleteStop(ctx, tenantID, job.ID, delivery.ID, "integration"); err == nil {
		t.Fatal("expected POD required for delivery complete")
	}

	if _, err := svc.ArriveStop(ctx, tenantID, job.ID, delivery.ID, "integration"); err != nil {
		t.Fatal(err)
	}
	pod, err := svc.SubmitPOD(ctx, tenantID, dispatch.POD{
		JobID: job.ID, StopID: delivery.ID, SignedBy: "Receiver", Notes: "ok",
		CapturedBy: "integration", Lat: 33.56, Lng: -7.64,
	})
	if err != nil {
		t.Fatal(err)
	}
	if pod.ID == "" {
		t.Fatal("empty pod id")
	}
	if _, err := svc.CompleteStop(ctx, tenantID, job.ID, delivery.ID, "integration"); err != nil {
		t.Fatal(err)
	}

	done, err := svc.GetJob(ctx, tenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != dispatch.StatusCompleted {
		t.Fatalf("want completed got %s", done.Status)
	}
}

func TestDispatchETAWorkerUpdatesAndLate(t *testing.T) {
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

	tenantID := "org_atlas"
	var vehicleID, driverID string
	err = pool.QueryRow(ctx, `
		SELECT id FROM vehicles WHERE tenant_id=$1 ORDER BY plate LIMIT 1`, tenantID).Scan(&vehicleID)
	if err != nil || vehicleID == "" {
		t.Skip("no seed vehicle")
	}
	err = pool.QueryRow(ctx, `
		SELECT id FROM drivers WHERE tenant_id=$1 ORDER BY name LIMIT 1`, tenantID).Scan(&driverID)
	if err != nil || driverID == "" {
		t.Skip("no seed driver")
	}

	svc := &dispatchpg.Service{Repo: &dispatchpg.JobRepo{Pool: pool}}
	past := time.Now().UTC().Add(-30 * time.Minute)
	job, err := svc.CreateJob(ctx, tenantID, dispatch.CreateJobInput{
		Reference: "IT-ETA-" + ids.New("ref")[4:10],
		CreatedBy: "integration",
		Stops: []dispatch.StopInput{
			{Kind: dispatch.StopDelivery, Address: "Near", Lat: 33.5731, Lng: -7.5898, WindowEnd: &past},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AssignJob(ctx, tenantID, job.ID, vehicleID, driverID, "integration"); err != nil {
		t.Fatal(err)
	}

	w := &dispatchworker.ETAWorker{Pool: pool, Svc: svc}
	evt := eventbus.Envelope{
		Type:           eventbus.TypePositionReceived,
		TenantID:       tenantID,
		IdempotencyKey: "it-eta:" + job.ID + ":" + time.Now().UTC().Format(time.RFC3339Nano),
		Payload: map[string]any{
			"vehicleId": vehicleID,
			"lat":       33.5731,
			"lng":       -7.5898,
			"speedKmh":  40.0,
		},
	}
	if err := w.Handle(ctx, evt); err != nil {
		t.Fatal(err)
	}

	got, err := svc.GetJob(ctx, tenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Stops) == 0 || got.Stops[0].EtaAt == nil {
		t.Fatal("expected ETA set on next stop")
	}
	var late bool
	_ = pool.QueryRow(ctx, `SELECT late_notified FROM job_stops WHERE id=$1`, got.Stops[0].ID).Scan(&late)
	if !late {
		t.Fatal("expected late_notified after past window")
	}
	var suggested bool
	_ = pool.QueryRow(ctx, `SELECT arrive_suggested FROM job_stops WHERE id=$1`, got.Stops[0].ID).Scan(&suggested)
	if !suggested {
		t.Fatal("expected arrive_suggested when near stop (default suggest mode)")
	}
}
