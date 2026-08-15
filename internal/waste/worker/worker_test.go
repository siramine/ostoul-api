package worker

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/geofences"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type stubStore struct {
	entitled bool
	stops    []waste.RunStop
	entered  map[string]time.Time
	serviced map[string]bool
	swept    []string
}

func (s *stubStore) TenantHasWaste(context.Context, string) (bool, error) {
	return s.entitled, nil
}
func (s *stubStore) ListActiveRunStopsByVehicle(context.Context, string, string) ([]waste.RunStop, error) {
	return s.stops, nil
}
func (s *stubStore) MarkStopEntered(_ context.Context, _, runID, stopID string, at time.Time, _ string, _, _ *float64) error {
	if s.entered == nil {
		s.entered = map[string]time.Time{}
	}
	key := runID + ":" + stopID
	if _, ok := s.entered[key]; !ok {
		s.entered[key] = at
		for i := range s.stops {
			if s.stops[i].RunID == runID && s.stops[i].StopID == stopID {
				t := at
				s.stops[i].EnteredAt = &t
			}
		}
	}
	return nil
}
func (s *stubStore) ClearStopEntered(_ context.Context, _, runID, stopID string) error {
	key := runID + ":" + stopID
	delete(s.entered, key)
	for i := range s.stops {
		if s.stops[i].RunID == runID && s.stops[i].StopID == stopID {
			s.stops[i].EnteredAt = nil
		}
	}
	return nil
}
func (s *stubStore) ServiceStop(_ context.Context, _, runID, stopID string, in waste.ServiceStopInput) (waste.RunStop, error) {
	if in.Method != waste.VerifyDwell {
		return waste.RunStop{}, apperr.Validation("bad method")
	}
	if s.serviced == nil {
		s.serviced = map[string]bool{}
	}
	s.serviced[runID+":"+stopID] = true
	return waste.RunStop{RunID: runID, StopID: stopID, Status: waste.StopServiced, VerifyMethod: waste.VerifyDwell}, nil
}
func (s *stubStore) ListRunsNeedingMissSweep(context.Context, string, int) ([]waste.Run, error) {
	return []waste.Run{{ID: "wrn_old", TenantID: "t1", Status: waste.RunInProgress, RunDate: "2026-08-14"}}, nil
}
func (s *stubStore) SweepRunMisses(_ context.Context, _, runID, _ string) (int, error) {
	s.swept = append(s.swept, runID)
	return 1, nil
}

type stubGeo struct{}

func (stubGeo) Get(context.Context, string, string) (geofences.Geofence, error) {
	return geofences.Geofence{}, apperr.NotFound("geofence")
}

func TestProgressWorker_GeofenceEnteredMarksEntry(t *testing.T) {
	store := &stubStore{
		entitled: true,
		stops: []waste.RunStop{{
			RunID: "wrn_1", StopID: "wsp_1", GeofenceID: "geo_1", Status: waste.StopPending, RadiusM: 50,
		}},
	}
	w := &ProgressWorker{Svc: store, ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil }}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypeGeofenceEntered, TenantID: "t1", OccurredAt: time.Now().UTC(),
		IdempotencyKey: "k1",
		Payload:        map[string]any{"vehicleId": "veh_1", "geofenceId": "geo_1", "lat": 33.5, "lng": -7.6},
	})
	if err != nil {
		t.Fatal(err)
	}
	if store.entered["wrn_1:wsp_1"].IsZero() {
		t.Fatal("expected entered_at")
	}
}

func TestProgressWorker_DwellServicesStop(t *testing.T) {
	entered := time.Now().UTC().Add(-60 * time.Second)
	lat, lng := 33.5, -7.6
	store := &stubStore{
		entitled: true,
		stops: []waste.RunStop{{
			RunID: "wrn_1", StopID: "wsp_1", Status: waste.StopPending,
			Lat: &lat, Lng: &lng, RadiusM: 80, EnteredAt: &entered,
		}},
		entered: map[string]time.Time{"wrn_1:wsp_1": entered},
	}
	w := &ProgressWorker{
		Svc: store, Geofences: stubGeo{},
		ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	err := w.Handle(context.Background(), eventbus.Envelope{
		Type: eventbus.TypePositionReceived, TenantID: "t1", OccurredAt: time.Now().UTC(),
		Payload: map[string]any{"vehicleId": "veh_1", "lat": 33.5001, "lng": -7.6001},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !store.serviced["wrn_1:wsp_1"] {
		t.Fatal("expected dwell service")
	}
}

func TestProgressWorker_SweepTick(t *testing.T) {
	store := &stubStore{entitled: true}
	w := &ProgressWorker{
		Svc: store,
		ClaimIdempotency: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	if err := w.TickForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.swept) != 1 || store.swept[0] != "wrn_old" {
		t.Fatalf("swept=%v", store.swept)
	}
}
