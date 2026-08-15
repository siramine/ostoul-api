package construction_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

func TestEngineHoursAttrKeys(t *testing.T) {
	h := telemetry.EngineHours(map[string]any{"engineHours": 42.0})
	if h == nil || *h != 42 {
		t.Fatalf("got %v", h)
	}
	if telemetry.EngineHours(map[string]any{"engineHours": -1}) != nil {
		t.Fatal("reject negative")
	}
}

func TestSourceConstants(t *testing.T) {
	if construction.SourceCAN != "can" || construction.SourceEstimated != "estimated" {
		t.Fatal("source constants")
	}
}
