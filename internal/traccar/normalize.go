package traccar

import (
	"context"
	"fmt"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// DefaultNormalizer converts classic Traccar units into Ostoul telemetry.
type DefaultNormalizer struct {
	// AttrAllowlist (OSTOUL_ATTR_ALLOWLIST) drops unknown keys from persisted attributes.
	AttrAllowlist bool
	Metrics       *observ.Registry
}

func (n DefaultNormalizer) Position(_ context.Context, raw RawPosition, mapping devices.Mapping) (telemetry.Position, error) {
	recorded := raw.FixTime.Time
	if recorded.IsZero() {
		recorded = raw.DeviceTime.Time
	}
	if recorded.IsZero() {
		recorded = time.Now().UTC()
	}

	attrs := raw.Attributes
	if attrs == nil {
		attrs = map[string]any{}
	}

	var ignition *bool
	if v, ok := attrs["ignition"].(bool); ok {
		ignition = &v
	}

	if n.AttrAllowlist {
		kept, dropped := telemetry.FilterAttributesKeepAllowlistedCounted(attrs)
		if dropped > 0 {
			n.Metrics.Add("ostoul_traccar_attrs_dropped_total", int64(dropped), nil)
		}
		if kept == nil {
			attrs = map[string]any{}
		} else {
			attrs = kept
		}
	}

	// Traccar speed is typically knots; convert to km/h for Ostoul.
	speedKmh := raw.Speed * 1.852

	id := ids.New("pos")
	if raw.ID != 0 {
		id = PositionIdempotencyKey(raw.DeviceID, raw.ID)
	}

	return telemetry.Position{
		ID:         id,
		TenantID:   mapping.TenantID,
		DeviceID:   mapping.OstoulDeviceID,
		VehicleID:  mapping.VehicleID,
		Lat:        raw.Latitude,
		Lng:        raw.Longitude,
		SpeedKmh:   speedKmh,
		Heading:    raw.Course,
		AltitudeM:  raw.Altitude,
		Ignition:   ignition,
		RecordedAt: recorded.UTC(),
		ReceivedAt: time.Now().UTC(),
		Attributes: attrs,
	}, nil
}

// StubMapper is an in-memory mapper for scaffolding / tests.
type StubMapper struct {
	ByTraccar map[string]devices.Mapping
	ByOstoul  map[string]devices.Mapping
}

func NewStubMapper() *StubMapper {
	return &StubMapper{
		ByTraccar: map[string]devices.Mapping{},
		ByOstoul:  map[string]devices.Mapping{},
	}
}

func (m *StubMapper) OstoulID(_ context.Context, traccarDeviceID string) (devices.Mapping, error) {
	if v, ok := m.ByTraccar[traccarDeviceID]; ok {
		return v, nil
	}
	return devices.Mapping{}, apperr.NotFound("device mapping")
}

func (m *StubMapper) TraccarID(_ context.Context, ostoulDeviceID string) (devices.Mapping, error) {
	if v, ok := m.ByOstoul[ostoulDeviceID]; ok {
		return v, nil
	}
	return devices.Mapping{}, apperr.NotFound("device mapping")
}

func (m *StubMapper) Upsert(_ context.Context, mapping devices.Mapping) error {
	m.ByTraccar[mapping.TraccarDeviceID] = mapping
	m.ByOstoul[mapping.OstoulDeviceID] = mapping
	return nil
}

// NoopCommandClient rejects outbound commands — used when no Traccar token is configured.
type NoopCommandClient struct{}

func (NoopCommandClient) SendCommand(context.Context, string, string, map[string]any) (string, error) {
	return "", fmt.Errorf("traccar api token not configured")
}
