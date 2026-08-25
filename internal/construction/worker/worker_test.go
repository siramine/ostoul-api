package worker_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/construction"
	cxworker "github.com/ostoul/ostoul-api/internal/construction/worker"
	"github.com/ostoul/ostoul-api/internal/eventbus"
)

type stubHours struct {
	entitled bool
	calls    int
	lastCAN  *float64
	lastIgn  bool
}

func (s *stubHours) TenantHasConstruction(context.Context, string) (bool, error) {
	return s.entitled, nil
}

func (s *stubHours) AdvanceHours(_ context.Context, _, _ string, _ time.Time, canHours *float64, ignition bool) (construction.AdvanceResult, error) {
	s.calls++
	s.lastCAN = canHours
	s.lastIgn = ignition
	return construction.AdvanceResult{Applied: true}, nil
}

func TestConstructionHoursWorker_SkipsWhenNotEntitled(t *testing.T) {
	stub := &stubHours{entitled: false}
	claims := 0
	w := &cxworker.Worker{
		Svc: stub,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) {
			claims++
			return true, nil
		},
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "t1", IdempotencyKey: "pos_1",
		Payload: map[string]any{"vehicleId": "v1", "ignition": true},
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

func TestConstructionHoursWorker_AdvancesWithCAN(t *testing.T) {
	stub := &stubHours{entitled: true}
	claims := 0
	w := &cxworker.Worker{
		Svc: stub,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) {
			claims++
			return true, nil
		},
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "t1", OccurredAt: time.Now().UTC(),
		IdempotencyKey: "pos_2",
		Payload: map[string]any{
			"vehicleId":  "v1",
			"ignition":   true,
			"attributes": map[string]any{"engineHours": 12.5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if stub.calls != 1 || stub.lastCAN == nil || *stub.lastCAN != 12.5 || !stub.lastIgn {
		t.Fatalf("calls=%d can=%v ign=%v", stub.calls, stub.lastCAN, stub.lastIgn)
	}
	if claims != 1 {
		t.Fatalf("expected one claim, got %d", claims)
	}
}

func TestConstructionHoursWorker_SkipsAdvanceOnDuplicateClaim(t *testing.T) {
	stub := &stubHours{entitled: true}
	w := &cxworker.Worker{
		Svc: stub,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) {
			return false, nil
		},
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "t1", IdempotencyKey: "pos_dup",
		Payload: map[string]any{"vehicleId": "v1", "ignition": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if stub.calls != 0 {
		t.Fatalf("duplicate claim must not advance hours, calls=%d", stub.calls)
	}
}
