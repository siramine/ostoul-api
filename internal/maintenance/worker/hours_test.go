package worker_test

import (
	"context"
	"testing"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	mworker "github.com/ostoul/ostoul-api/internal/maintenance/worker"
)

type stubHook struct {
	entitled bool
	calls    int
	hours    float64
	vehicle  string
	results  []maintenance.HourThresholdResult
}

func (s *stubHook) TenantHasMaintenanceDepth(context.Context, string) (bool, error) {
	return s.entitled, nil
}

func (s *stubHook) EvaluateHourThresholds(_ context.Context, _, vehicleID string, hours float64) ([]maintenance.HourThresholdResult, error) {
	s.calls++
	s.vehicle = vehicleID
	s.hours = hours
	return s.results, nil
}

type stubAlerts struct {
	created int
	lastType string
}

func (s *stubAlerts) Create(_ context.Context, a alerts.Alert) (alerts.Alert, error) {
	s.created++
	s.lastType = a.Type
	a.ID = "al_test"
	return a, nil
}

func TestConstructionMaintenanceWorker_SkipsWhenNotEntitled(t *testing.T) {
	stub := &stubHook{entitled: false}
	claims := 0
	w := &mworker.Worker{
		Svc: stub,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) {
			claims++
			return true, nil
		},
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypeConstructionHoursUpdated, TenantID: "t1", IdempotencyKey: "k1",
		Payload: map[string]any{"vehicleId": "v1", "hours": 100.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if stub.calls != 0 {
		t.Fatalf("calls %d", stub.calls)
	}
	if claims != 0 {
		t.Fatalf("must not claim when not entitled, got %d", claims)
	}
}

func TestConstructionMaintenanceWorker_EvaluatesAndAlerts(t *testing.T) {
	stub := &stubHook{
		entitled: true,
		results: []maintenance.HourThresholdResult{
			{ScheduleID: "mhs1", WorkOrderID: "wo1", TemplateID: "mtp1", VehicleID: "v1", DueHours: 250, Hours: 251},
		},
	}
	al := &stubAlerts{}
	w := &mworker.Worker{
		Svc: stub, Alerts: al,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypeConstructionHoursUpdated, TenantID: "t1", IdempotencyKey: "k2",
		Payload: map[string]any{"vehicleId": "v1", "hours": 251.0, "source": "can", "delta": 1.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if stub.calls != 1 || stub.vehicle != "v1" || stub.hours != 251 {
		t.Fatalf("calls=%d vehicle=%s hours=%v", stub.calls, stub.vehicle, stub.hours)
	}
	if al.created != 1 || al.lastType != "maintenance_hours_due" {
		t.Fatalf("alerts created=%d type=%s", al.created, al.lastType)
	}
}

func TestConstructionMaintenanceWorker_IgnoresOtherEvents(t *testing.T) {
	stub := &stubHook{entitled: true}
	w := &mworker.Worker{Svc: stub}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "t1",
		Payload: map[string]any{"vehicleId": "v1", "hours": 10.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if stub.calls != 0 {
		t.Fatalf("calls %d", stub.calls)
	}
}
