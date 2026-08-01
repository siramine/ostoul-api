package flags_test

import (
	"context"
	"testing"

	"github.com/ostoul/ostoul-api/internal/flags"
)

type mapLookup map[string]struct {
	enabled bool
}

func (m mapLookup) FlagEnabled(_ context.Context, tenantID, name string) (bool, bool, error) {
	v, ok := m[tenantID+"|"+name]
	if !ok {
		return false, false, nil
	}
	return v.enabled, true, nil
}

func TestAllowedDefaultOn(t *testing.T) {
	s := &flags.Service{Flags: mapLookup{}}
	if !s.Allowed(context.Background(), "t1", flags.KeyOTAEnabled, true) {
		t.Fatal("missing flag should allow when defaultOn")
	}
	s.Flags = mapLookup{"t1|" + flags.KeyOTAEnabled: {enabled: false}}
	if s.Allowed(context.Background(), "t1", flags.KeyOTAEnabled, true) {
		t.Fatal("explicit disabled should deny")
	}
}

func TestAllowedDefaultOff(t *testing.T) {
	s := &flags.Service{Flags: mapLookup{}}
	if s.Allowed(context.Background(), "t1", flags.KeyExperimentalWSFleet, false) {
		t.Fatal("missing flag should deny when defaultOff")
	}
	s.Flags = mapLookup{"t1|" + flags.KeyExperimentalWSFleet: {enabled: true}}
	if !s.Enabled(context.Background(), "t1", flags.KeyExperimentalWSFleet) {
		t.Fatal("expected enabled")
	}
}

func TestRequire(t *testing.T) {
	s := &flags.Service{Flags: mapLookup{}}
	if err := s.Require(context.Background(), "t1", "x", true); err != nil {
		t.Fatal(err)
	}
	if err := s.Require(context.Background(), "t1", "x", false); err == nil {
		t.Fatal("expected forbidden")
	}
}
