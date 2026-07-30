package kafka

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
)

func TestRunWithRetryEventuallySucceeds(t *testing.T) {
	var calls atomic.Int32
	opts := HandlerLoopOptions{
		Name: "test",
		Handle: func(context.Context, eventbus.Envelope) error {
			if calls.Add(1) < 3 {
				return errors.New("transient")
			}
			return nil
		},
		Policy: eventbus.RetryPolicy{MaxAttempts: 5, Backoff: time.Millisecond, MaxBackoff: 5 * time.Millisecond},
		Log:    slog.Default(),
		Metrics: observ.NewRegistry("test"),
	}
	err := runWithRetry(context.Background(), opts, opts.Policy, eventbus.Envelope{ID: "e1"})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestRunWithRetryExhausts(t *testing.T) {
	opts := HandlerLoopOptions{
		Name: "test",
		Handle: func(context.Context, eventbus.Envelope) error {
			return errors.New("boom")
		},
		Policy: eventbus.RetryPolicy{MaxAttempts: 3, Backoff: time.Millisecond, MaxBackoff: time.Millisecond},
		Log:    slog.Default(),
	}
	err := runWithRetry(context.Background(), opts, opts.Policy, eventbus.Envelope{ID: "e1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAsDecodeError(t *testing.T) {
	de := &DecodeError{Err: errors.New("bad json")}
	got, ok := AsDecodeError(de)
	if !ok || got.Err.Error() != "bad json" {
		t.Fatalf("%v %v", ok, got)
	}
	if _, ok := AsDecodeError(errors.New("other")); ok {
		t.Fatal("expected false")
	}
}
