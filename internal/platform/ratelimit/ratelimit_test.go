package ratelimit_test

import (
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/ratelimit"
)

func TestLimiterAllowAndTrip(t *testing.T) {
	l := ratelimit.New(time.Minute, 3)
	for i := 0; i < 3; i++ {
		if !l.Allow("k") {
			t.Fatalf("hit %d should allow", i)
		}
	}
	if l.Allow("k") {
		t.Fatal("expected rate limit")
	}
	if !l.Allow("other") {
		t.Fatal("other key should allow")
	}
}

func TestLimiterNilAllows(t *testing.T) {
	var l *ratelimit.Limiter
	if !l.Allow("any") {
		t.Fatal("nil limiter should allow")
	}
}

func TestKeyLimiterImplemented(t *testing.T) {
	var _ ratelimit.KeyLimiter = ratelimit.New(time.Minute, 1)
	var _ ratelimit.KeyLimiter = (*ratelimit.Shared)(nil)
}

func TestSharedNilAllows(t *testing.T) {
	var s *ratelimit.Shared
	if !s.Allow("k") {
		t.Fatal("nil shared should allow")
	}
	s = &ratelimit.Shared{} // no pool
	if !s.Allow("k") {
		t.Fatal("shared without pool should allow")
	}
}
