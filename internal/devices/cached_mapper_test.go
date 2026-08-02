package devices_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type stubMapper struct {
	byTraccar map[string]devices.Mapping
	hits      int
}

func (s *stubMapper) OstoulID(_ context.Context, id string) (devices.Mapping, error) {
	s.hits++
	if m, ok := s.byTraccar[id]; ok {
		return m, nil
	}
	return devices.Mapping{}, apperr.NotFound("device mapping")
}

func (s *stubMapper) TraccarID(_ context.Context, id string) (devices.Mapping, error) {
	s.hits++
	for _, m := range s.byTraccar {
		if m.OstoulDeviceID == id {
			return m, nil
		}
	}
	return devices.Mapping{}, apperr.NotFound("device mapping")
}

func (s *stubMapper) Upsert(_ context.Context, m devices.Mapping) error {
	if s.byTraccar == nil {
		s.byTraccar = map[string]devices.Mapping{}
	}
	s.byTraccar[m.TraccarDeviceID] = m
	return nil
}

func TestCachedMapper_OstoulID(t *testing.T) {
	inner := &stubMapper{byTraccar: map[string]devices.Mapping{
		"1001": {OstoulDeviceID: "dev1", TraccarDeviceID: "1001", TenantID: "org1", VehicleID: "veh1"},
	}}
	c := devices.NewCachedMapper(inner, time.Minute)

	m1, err := c.OstoulID(context.Background(), "1001")
	if err != nil || m1.VehicleID != "veh1" {
		t.Fatalf("first: %+v %v", m1, err)
	}
	m2, err := c.OstoulID(context.Background(), "1001")
	if err != nil || m2.VehicleID != "veh1" {
		t.Fatalf("second: %+v %v", m2, err)
	}
	if inner.hits != 1 {
		t.Fatalf("expected 1 inner hit, got %d", inner.hits)
	}
}
