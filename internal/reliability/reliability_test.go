package reliability_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/reliability"
	"github.com/ostoul/ostoul-api/internal/vehicles"
)

func TestEffectivePresence(t *testing.T) {
	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	fresh := now.Add(-30 * time.Second)
	old := now.Add(-10 * time.Minute)

	cases := []struct {
		name     string
		presence string
		updated  time.Time
		staleSec float64
		want     string
	}{
		{"offline stays", string(vehicles.PresenceOffline), fresh, 180, "offline"},
		{"stale stays", string(vehicles.PresenceStale), fresh, 180, "stale"},
		{"online fresh", string(vehicles.PresenceOnline), fresh, 180, "online"},
		{"online expired", string(vehicles.PresenceOnline), old, 180, "stale"},
		{"empty offline", "", fresh, 180, "offline"},
		{"default stale after", string(vehicles.PresenceOnline), now.Add(-4 * time.Minute), 0, "stale"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reliability.EffectivePresence(tc.presence, tc.updated, tc.staleSec, now)
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
