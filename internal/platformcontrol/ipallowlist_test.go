package platformcontrol

import (
	"net"
	"testing"
)

func TestIPPermitted(t *testing.T) {
	ip := net.ParseIP("203.0.113.42")
	if !IPPermitted(ip, nil) {
		t.Fatal("empty list should permit")
	}
	if !IPPermitted(ip, []string{"203.0.113.0/24"}) {
		t.Fatal("CIDR should match")
	}
	if IPPermitted(ip, []string{"10.0.0.0/8"}) {
		t.Fatal("wrong CIDR should not match")
	}
	if !IPPermitted(ip, []string{"203.0.113.42"}) {
		t.Fatal("exact IP should match")
	}
}

func TestParseClientIP(t *testing.T) {
	if got := ParseClientIP("203.0.113.1, 10.0.0.1", ""); got == nil || got.String() != "203.0.113.1" {
		t.Fatalf("xff=%v", got)
	}
	if got := ParseClientIP("", "203.0.113.2:1234"); got == nil || got.String() != "203.0.113.2" {
		t.Fatalf("remote=%v", got)
	}
}
