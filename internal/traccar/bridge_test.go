package traccar_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/devices"
	membus "github.com/ostoul/ostoul-api/internal/eventbus/memory"
	"github.com/ostoul/ostoul-api/internal/ingestion"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/traccar"
)

func TestBridge_OnPosition(t *testing.T) {
	mapper := traccar.NewStubMapper()
	_ = mapper.Upsert(context.Background(), devices.Mapping{
		OstoulDeviceID:  "dev_1",
		TraccarDeviceID: "42",
		TenantID:        "org_atlas",
		VehicleID:       "veh_1",
	})

	store := telemetry.NewMemoryStore()
	bus := membus.New()
	bridge := &traccar.Bridge{
		Mapper:     mapper,
		Normalizer: traccar.DefaultNormalizer{},
		Pipeline:   &ingestion.Pipeline{Store: store, Bus: bus},
	}

	err := bridge.OnPosition(context.Background(), traccar.RawPosition{
		ID:        1,
		DeviceID:  42,
		Latitude:  33.57,
		Longitude: -7.58,
		Speed:     10, // knots → km/h
		FixTime:   traccar.TraccarTime{Time: time.Now().UTC()},
	})
	if err != nil {
		t.Fatal(err)
	}
}
