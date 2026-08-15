package worker_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/fieldservice"
	"github.com/ostoul/ostoul-api/internal/fieldservice/worker"
)

type memBus struct {
	mu   sync.Mutex
	evts []eventbus.Envelope
}

func (m *memBus) Publish(_ context.Context, evt eventbus.Envelope) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evts = append(m.evts, evt)
	return nil
}

func (m *memBus) Subscribe(eventbus.Subscription) error { return nil }

func (m *memBus) Close(context.Context) error { return nil }

func (m *memBus) count(t eventbus.Type) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, e := range m.evts {
		if e.Type == t {
			n++
		}
	}
	return n
}

type memAlerts struct {
	created []alerts.Alert
}

func (m *memAlerts) Create(_ context.Context, a alerts.Alert) (alerts.Alert, error) {
	a.ID = "al_fs_" + a.Type
	m.created = append(m.created, a)
	return a, nil
}

type claimStore struct {
	mu   sync.Mutex
	keys map[string]bool
}

func newClaimStore() *claimStore {
	return &claimStore{keys: map[string]bool{}}
}

func (c *claimStore) Claim(_ context.Context, _, key string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keys[key] {
		return false, nil
	}
	c.keys[key] = true
	return true, nil
}

type fakeSLAStore struct {
	breaches []fieldservice.DueSLABreach
	rescues  []fieldservice.DueSLARescue
	events   []fieldservice.RecordSLAEventInput
	created  bool // when true, RecordSLAEvent returns created=false
	lookup   map[string]fieldservice.DueSLARescue
}

func (f *fakeSLAStore) ListDueSLABreaches(context.Context, int) ([]fieldservice.DueSLABreach, error) {
	return f.breaches, nil
}
func (f *fakeSLAStore) ListDueSLARescues(context.Context, int) ([]fieldservice.DueSLARescue, error) {
	return f.rescues, nil
}
func (f *fakeSLAStore) RecordSLAEvent(_ context.Context, _ string, in fieldservice.RecordSLAEventInput) (fieldservice.SLAEvent, bool, error) {
	f.events = append(f.events, in)
	if f.created {
		return fieldservice.SLAEvent{}, false, nil
	}
	return fieldservice.SLAEvent{ID: "fse_1", Kind: in.Kind, JobID: in.JobID}, true, nil
}
func (f *fakeSLAStore) SetSLAEventAlertID(context.Context, string, string, string) error { return nil }
func (f *fakeSLAStore) LookupOpenJobForRescue(_ context.Context, _, jobID string) (fieldservice.DueSLARescue, bool, error) {
	if f.lookup == nil {
		return fieldservice.DueSLARescue{}, false, nil
	}
	r, ok := f.lookup[jobID]
	return r, ok, nil
}

func TestSLAWorkerBreachOnce(t *testing.T) {
	due := time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC)
	store := &fakeSLAStore{
		breaches: []fieldservice.DueSLABreach{{
			TenantID: "org_a", JobID: "job_1", VehicleID: "veh_1",
			Reference: "FS-1", Status: "in_progress", SLADueAt: due,
		}},
	}
	bus := &memBus{}
	al := &memAlerts{}
	claims := newClaimStore()
	w := &worker.SLAWorker{
		FS: store, Alerts: al, Bus: bus, ClaimIdempotency: claims.Claim,
	}
	if err := w.TickForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeFieldServiceSLABreached) != 1 {
		t.Fatalf("expected breach event, got %d", bus.count(eventbus.TypeFieldServiceSLABreached))
	}
	if len(al.created) != 1 || al.created[0].Type != "fieldservice_sla_breached" {
		t.Fatalf("alert=%+v", al.created)
	}
	if err := w.TickForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeFieldServiceSLABreached) != 1 {
		t.Fatalf("expected no duplicate breach, got %d", bus.count(eventbus.TypeFieldServiceSLABreached))
	}
}

func TestSLAWorkerRescueOnStatusChanged(t *testing.T) {
	due := time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC)
	completed := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	store := &fakeSLAStore{
		lookup: map[string]fieldservice.DueSLARescue{
			"job_2": {
				TenantID: "org_a", JobID: "job_2", Reference: "FS-2",
				Status: "completed", SLADueAt: &due, CompletedAt: completed,
			},
		},
	}
	bus := &memBus{}
	claims := newClaimStore()
	w := &worker.SLAWorker{
		FS: store, Bus: bus, ClaimIdempotency: claims.Claim,
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypeJobStatusChanged, TenantID: "org_a",
		IdempotencyKey: "job.status:job_2:completed:1",
		Payload:        map[string]any{"jobId": "job_2", "from": "in_progress", "to": "completed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bus.count(eventbus.TypeFieldServiceSLARescued) != 1 {
		t.Fatalf("expected rescue event, got %d", bus.count(eventbus.TypeFieldServiceSLARescued))
	}
	if len(store.events) != 1 || store.events[0].Kind != fieldservice.SLAEventRescued {
		t.Fatalf("events=%+v", store.events)
	}
}
