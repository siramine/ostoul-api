package telemetry

import (
	"context"
	"sync"
	"time"
)

// MemoryStore is an in-memory Store for local development.
type MemoryStore struct {
	mu    sync.RWMutex
	items []Position
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{items: make([]Position, 0)}
}

func (s *MemoryStore) Insert(_ context.Context, p Position) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, p)
	return nil
}

func (s *MemoryStore) LatestByVehicle(_ context.Context, tenantID, vehicleID string) (Position, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest Position
	found := false
	for _, p := range s.items {
		if p.TenantID == tenantID && p.VehicleID == vehicleID {
			if !found || p.RecordedAt.After(latest.RecordedAt) {
				latest = p
				found = true
			}
		}
	}
	if !found {
		return Position{}, errNotFound
	}
	return latest, nil
}

func (s *MemoryStore) History(_ context.Context, tenantID, vehicleID string, from, to time.Time) ([]Position, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Position, 0)
	for _, p := range s.items {
		if p.TenantID != tenantID || p.VehicleID != vehicleID {
			continue
		}
		if !from.IsZero() && p.RecordedAt.Before(from) {
			continue
		}
		if !to.IsZero() && p.RecordedAt.After(to) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

var errNotFound = &storeError{msg: "position not found"}

type storeError struct{ msg string }

func (e *storeError) Error() string { return e.msg }
