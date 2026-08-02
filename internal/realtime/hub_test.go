package realtime

import (
	"testing"
	"time"
)

func TestParsePayload(t *testing.T) {
	tid, eid, ok := ParsePayload("org1|veh_1")
	if !ok || tid != "org1" || eid != "veh_1" {
		t.Fatalf("got %q %q %v", tid, eid, ok)
	}
	if _, _, ok := ParsePayload("missing"); ok {
		t.Fatal("expected false")
	}
	if _, _, ok := ParsePayload("|"); ok {
		t.Fatal("expected false")
	}
}

func TestHubPublishSubscribe(t *testing.T) {
	h := NewHub()
	h.CoalesceWindow = -1 // immediate deliver for unit test
	ch, cancel := h.Subscribe("org1")
	defer cancel()

	h.Publish(Signal{Kind: KindPosition, TenantID: "org1", EntityID: "v1"})
	select {
	case sig := <-ch:
		if sig.EntityID != "v1" || sig.Kind != KindPosition {
			t.Fatalf("unexpected %#v", sig)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for signal")
	}

	// Other tenant must not receive.
	h.Publish(Signal{Kind: KindAlert, TenantID: "org2", EntityID: "a1"})
	select {
	case sig := <-ch:
		t.Fatalf("unexpected cross-tenant signal %#v", sig)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestHubDropWhenBufferFull(t *testing.T) {
	h := NewHub()
	h.CoalesceWindow = -1
	ch, cancel := h.Subscribe("org1")
	defer cancel()

	for i := 0; i < 300; i++ {
		h.Publish(Signal{Kind: KindPosition, TenantID: "org1", EntityID: "v"})
	}
	// Must not block; drain what we can.
	n := 0
	for {
		select {
		case <-ch:
			n++
		default:
			if n == 0 {
				t.Fatal("expected some buffered signals")
			}
			return
		}
	}
}

func TestHubCoalescePositions(t *testing.T) {
	h := NewHub()
	h.CoalesceWindow = 30 * time.Millisecond
	ch, cancel := h.Subscribe("org1")
	defer cancel()

	h.Publish(Signal{Kind: KindPosition, TenantID: "org1", EntityID: "v1"})
	h.Publish(Signal{Kind: KindPosition, TenantID: "org1", EntityID: "v1"})
	h.Publish(Signal{Kind: KindPosition, TenantID: "org1", EntityID: "v2"})

	got := map[string]int{}
	deadline := time.After(200 * time.Millisecond)
	for len(got) < 2 {
		select {
		case sig := <-ch:
			got[sig.EntityID]++
		case <-deadline:
			t.Fatalf("timeout; got %#v", got)
		}
	}
	if got["v1"] != 1 || got["v2"] != 1 {
		t.Fatalf("expected one wake per vehicle, got %#v", got)
	}
}
