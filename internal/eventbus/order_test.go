package eventbus_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
)

func TestPartitionKey(t *testing.T) {
	cases := []struct {
		name string
		evt  eventbus.Envelope
		want string
	}{
		{
			name: "vehicle",
			evt: eventbus.Envelope{
				TenantID: "org",
				ID:       "evt1",
				Payload:  map[string]any{"vehicleId": "veh_1", "deviceId": "dev_1"},
			},
			want: "veh_1",
		},
		{
			name: "device fallback",
			evt: eventbus.Envelope{
				TenantID: "org",
				Payload:  map[string]any{"deviceId": "dev_1"},
			},
			want: "dev_1",
		},
		{
			name: "tenant fallback",
			evt:  eventbus.Envelope{TenantID: "org", ID: "evt1"},
			want: "org",
		},
		{
			name: "id fallback",
			evt:  eventbus.Envelope{ID: "evt1"},
			want: "evt1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := eventbus.PartitionKey(tc.evt); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestIsStale(t *testing.T) {
	t0 := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Second)
	if eventbus.IsStale(time.Time{}, t0) {
		t.Fatal("empty last should not be stale")
	}
	if !eventbus.IsStale(t1, t0) {
		t.Fatal("older candidate should be stale")
	}
	if !eventbus.IsStale(t0, t0) {
		t.Fatal("equal should be stale")
	}
	if eventbus.IsStale(t0, t1) {
		t.Fatal("newer should not be stale")
	}
}

func TestWithinLateSkew(t *testing.T) {
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	if !eventbus.WithinLateSkew(now.Add(-10*time.Minute), now, 15*time.Minute) {
		t.Fatal("10m late within 15m skew")
	}
	if eventbus.WithinLateSkew(now.Add(-20*time.Minute), now, 15*time.Minute) {
		t.Fatal("20m late outside 15m skew")
	}
}

func TestRetryPolicyDelay(t *testing.T) {
	p := eventbus.DefaultRetry()
	d1 := p.Delay(1)
	d2 := p.Delay(2)
	d3 := p.Delay(3)
	if d1 != time.Second {
		t.Fatalf("delay1=%s", d1)
	}
	if d2 != 2*time.Second || d3 != 4*time.Second {
		t.Fatalf("delays %s %s %s", d1, d2, d3)
	}
	if p.Delay(20) > p.MaxBackoff {
		t.Fatal("should cap at max backoff")
	}
}
