package main

import (
	"testing"
	"time"
)

func TestDurationEnv(t *testing.T) {
	t.Setenv("OSTOUL_TEST_RETAIN", "")
	if got := durationEnv("OSTOUL_TEST_RETAIN", 72*time.Hour); got != 72*time.Hour {
		t.Fatalf("empty → default: got %s", got)
	}

	t.Setenv("OSTOUL_TEST_RETAIN", "12h")
	if got := durationEnv("OSTOUL_TEST_RETAIN", 72*time.Hour); got != 12*time.Hour {
		t.Fatalf("Go duration: got %s", got)
	}

	t.Setenv("OSTOUL_TEST_RETAIN", "2")
	if got := durationEnv("OSTOUL_TEST_RETAIN", 72*time.Hour); got != 48*time.Hour {
		t.Fatalf("integer days: got %s want 48h", got)
	}

	t.Setenv("OSTOUL_TEST_RETAIN", "not-a-duration")
	if got := durationEnv("OSTOUL_TEST_RETAIN", 24*time.Hour); got != 24*time.Hour {
		t.Fatalf("invalid → default: got %s", got)
	}
}
