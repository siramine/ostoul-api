package governance

import "testing"

func TestTTLDefaults(t *testing.T) {
	if DefaultTTLMinutes != 60 {
		t.Fatalf("default ttl: got %d", DefaultTTLMinutes)
	}
	if MaxTTLMinutes != 480 {
		t.Fatalf("max ttl: got %d", MaxTTLMinutes)
	}
}
