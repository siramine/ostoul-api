package vehicles_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/vehicles"
)

func TestDeriveMotion(t *testing.T) {
	ignOn := true
	ignOff := false
	cases := []struct {
		name     string
		speed    float64
		ignition *bool
		want     vehicles.Motion
	}{
		{"moving", 40, &ignOn, vehicles.MotionMoving},
		{"idling", 2, &ignOn, vehicles.MotionIdling},
		{"parked", 0, &ignOff, vehicles.MotionParked},
		{"parked nil ign zero", 0, nil, vehicles.MotionParked},
		{"idling nil ign slow", 3, nil, vehicles.MotionIdling},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := vehicles.DeriveMotion(tc.speed, tc.ignition)
			if got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestEffectiveStatus(t *testing.T) {
	cases := []struct {
		name     string
		presence vehicles.Presence
		motion   vehicles.Motion
		override vehicles.Status
		want     vehicles.Status
	}{
		{"moving online", vehicles.PresenceOnline, vehicles.MotionMoving, "", vehicles.StatusMoving},
		{"offline keeps last motion hidden", vehicles.PresenceOffline, vehicles.MotionMoving, "", vehicles.StatusOffline},
		{"stale is offline", vehicles.PresenceStale, vehicles.MotionIdling, "", vehicles.StatusOffline},
		{"maintenance override", vehicles.PresenceOnline, vehicles.MotionMoving, vehicles.StatusMaintenance, vehicles.StatusMaintenance},
		{"critical override", vehicles.PresenceOffline, vehicles.MotionParked, vehicles.StatusCritical, vehicles.StatusCritical},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := vehicles.EffectiveStatus(tc.presence, tc.motion, tc.override)
			if got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestEffectiveStatusAtReadTimeStale(t *testing.T) {
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	old := now.Add(-20 * time.Minute)
	fresh := now.Add(-30 * time.Second)
	st := vehicles.CurrentState{
		Presence:   vehicles.PresenceOnline,
		Motion:     vehicles.MotionMoving,
		UpdatedAt:  old,
		StaleAfter: 3 * time.Minute,
	}
	if got := vehicles.EffectiveStatusAt(st, now); got != vehicles.StatusOffline {
		t.Fatalf("20m-old updated_at online moving → want offline, got %s", got)
	}
	st.UpdatedAt = fresh
	if got := vehicles.EffectiveStatusAt(st, now); got != vehicles.StatusMoving {
		t.Fatalf("fresh updated_at online moving → want moving, got %s", got)
	}
}

func TestEffectiveStatusAtIgnoresLaggingDeviceFixTime(t *testing.T) {
	now := time.Date(2026, 8, 2, 21, 32, 0, 0, time.UTC)
	deviceFix := now.Add(-6 * time.Minute) // Kafka / device clock lag
	st := vehicles.CurrentState{
		Presence:       vehicles.PresenceOnline,
		Motion:         vehicles.MotionMoving,
		LastEventAt:    &deviceFix,
		LastPositionAt: &deviceFix,
		UpdatedAt:      now.Add(-20 * time.Second), // recently ingested
		StaleAfter:     3 * time.Minute,
	}
	if got := vehicles.EffectiveStatusAt(st, now); got != vehicles.StatusMoving {
		t.Fatalf("lagging fixTime with fresh updated_at → want moving, got %s", got)
	}
}
