package worker_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/construction"
	cxworker "github.com/ostoul/ostoul-api/internal/construction/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
)

type stubSite struct {
	entitled bool
	active   construction.ActiveAssignment
	found    bool
	recorded []construction.RecordMovementInput
	alerts   []alerts.Alert
}

func (s *stubSite) TenantHasConstruction(context.Context, string) (bool, error) {
	return s.entitled, nil
}
func (s *stubSite) FindActiveAssignment(context.Context, string, string, time.Time) (construction.ActiveAssignment, bool, error) {
	return s.active, s.found, nil
}
func (s *stubSite) RecordMovementEvent(_ context.Context, _ string, in construction.RecordMovementInput) (construction.MovementEvent, bool, error) {
	s.recorded = append(s.recorded, in)
	return construction.MovementEvent{ID: "cme_1", Kind: in.Kind}, true, nil
}
func (s *stubSite) AttachMovementAlert(context.Context, string, string, string) error { return nil }

type stubAlerts struct {
	created []alerts.Alert
}

func (a *stubAlerts) Create(_ context.Context, al alerts.Alert) (alerts.Alert, error) {
	al.ID = "al_1"
	a.created = append(a.created, al)
	return al, nil
}

func TestConstructionSiteWorker_UnauthorizedExit(t *testing.T) {
	svc := &stubSite{
		entitled: true,
		found:    true,
		active: construction.ActiveAssignment{
			Assignment: construction.Assignment{ID: "cas_1", VehicleID: "v1", WorksiteID: "cws_1"},
			GeofenceID: "geo_1", ScheduleStart: "07:00", ScheduleEnd: "18:00", Timezone: "UTC", SiteActive: true,
		},
	}
	al := &stubAlerts{}
	w := &cxworker.SiteWorker{
		Svc: svc, Alerts: al,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypeGeofenceExited, TenantID: "t1", IdempotencyKey: "pos1",
		OccurredAt: time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC),
		Payload:    map[string]any{"vehicleId": "v1", "geofenceId": "geo_1", "lat": 1.0, "lng": 2.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.recorded) != 1 || svc.recorded[0].Kind != construction.KindUnauthorizedSiteExit {
		t.Fatalf("recorded %+v", svc.recorded)
	}
	if len(al.created) != 1 || al.created[0].Type != "unauthorized_site_exit" {
		t.Fatalf("alerts %+v", al.created)
	}
}

func TestConstructionSiteWorker_AfterHoursMovement(t *testing.T) {
	svc := &stubSite{
		entitled: true,
		found:    true,
		active: construction.ActiveAssignment{
			Assignment: construction.Assignment{ID: "cas_1", VehicleID: "v1", WorksiteID: "cws_1"},
			GeofenceID: "geo_1", ScheduleStart: "07:00", ScheduleEnd: "18:00", Timezone: "UTC", SiteActive: true,
		},
	}
	al := &stubAlerts{}
	w := &cxworker.SiteWorker{
		Svc: svc, Alerts: al,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	// 20:00 UTC is outside 07:00–18:00
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "t1", IdempotencyKey: "pos2",
		OccurredAt: time.Date(2026, 8, 15, 20, 0, 0, 0, time.UTC),
		Payload:    map[string]any{"vehicleId": "v1", "speedKmh": 12.0, "lat": 1.0, "lng": 2.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.recorded) != 1 || svc.recorded[0].Kind != construction.KindAfterHoursMovement {
		t.Fatalf("recorded %+v", svc.recorded)
	}
	if len(al.created) != 1 || al.created[0].Type != "after_hours_movement" {
		t.Fatalf("alerts %+v", al.created)
	}
}

func TestConstructionSiteWorker_SkipsInSchedule(t *testing.T) {
	svc := &stubSite{
		entitled: true,
		found:    true,
		active: construction.ActiveAssignment{
			Assignment: construction.Assignment{ID: "cas_1", VehicleID: "v1", WorksiteID: "cws_1"},
			GeofenceID: "geo_1", ScheduleStart: "07:00", ScheduleEnd: "18:00", Timezone: "UTC", SiteActive: true,
		},
	}
	w := &cxworker.SiteWorker{
		Svc: svc,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "t1",
		OccurredAt: time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC),
		Payload:    map[string]any{"vehicleId": "v1", "speedKmh": 20.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.recorded) != 0 {
		t.Fatalf("should skip in-schedule motion, got %+v", svc.recorded)
	}
}

func TestConstructionSiteWorker_SkipsWhenNotEntitled(t *testing.T) {
	svc := &stubSite{entitled: false}
	w := &cxworker.SiteWorker{
		Svc: svc,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypeGeofenceExited, TenantID: "t1", IdempotencyKey: "x",
		Payload: map[string]any{"vehicleId": "v1", "geofenceId": "geo_1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.recorded) != 0 {
		t.Fatal("should skip")
	}
}
