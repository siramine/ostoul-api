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
	"github.com/ostoul/ostoul-api/pkg/apperr"
	kafkago "github.com/segmentio/kafka-go"
)

type stubRawProc struct {
	calls atomic.Int32
	err   error
	nFail int32
}

func (s *stubRawProc) ProcessBody(context.Context, []byte) error {
	n := s.calls.Add(1)
	if s.nFail > 0 && n <= s.nFail {
		if s.err != nil {
			return s.err
		}
		return errors.New("transient")
	}
	if s.nFail == 0 && s.err != nil {
		return s.err
	}
	return nil
}

type memRawDLQ struct {
	puts atomic.Int32
	err  error
}

func (m *memRawDLQ) PutWithCoords(context.Context, eventbus.Envelope, error, int, string, string, int, int64) error {
	return nil
}

func (m *memRawDLQ) PutRaw(context.Context, string, string, []byte, error, int, string, int, int64) error {
	m.puts.Add(1)
	return m.err
}

func TestProcessRawWithRetryEventuallySucceeds(t *testing.T) {
	proc := &stubRawProc{nFail: 2}
	opts := RawHandlerLoopOptions{
		Name:    "test",
		Process: proc,
		Policy:  eventbus.RetryPolicy{MaxAttempts: 5, Backoff: time.Millisecond, MaxBackoff: 5 * time.Millisecond},
		Log:     slog.Default(),
		Metrics: observ.NewRegistry("test"),
	}
	err := processRawWithRetry(context.Background(), opts, opts.Policy, defaultClassifyRawError, [][]byte{[]byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if proc.calls.Load() != 3 {
		t.Fatalf("calls=%d", proc.calls.Load())
	}
}

func TestProcessRawWithRetryPoisonSkipsRetries(t *testing.T) {
	proc := &stubRawProc{err: apperr.Validation("bad")}
	opts := RawHandlerLoopOptions{
		Name:    "test",
		Process: proc,
		Policy:  eventbus.RetryPolicy{MaxAttempts: 5, Backoff: time.Millisecond, MaxBackoff: time.Millisecond},
		Log:     slog.Default(),
	}
	err := processRawWithRetry(context.Background(), opts, opts.Policy, defaultClassifyRawError, [][]byte{[]byte(`nope`)})
	if err == nil {
		t.Fatal("expected error")
	}
	if proc.calls.Load() != 1 {
		t.Fatalf("poison should not retry; calls=%d", proc.calls.Load())
	}
}

func TestApplyRawBodiesUsesBatchProcessor(t *testing.T) {
	proc := &stubBatchProc{}
	if err := applyRawBodies(context.Background(), proc, [][]byte{[]byte("a"), []byte("b")}); err != nil {
		t.Fatal(err)
	}
	if proc.batchCalls.Load() != 1 {
		t.Fatalf("batchCalls=%d", proc.batchCalls.Load())
	}
	if proc.calls.Load() != 0 {
		t.Fatalf("single ProcessBody should not run; calls=%d", proc.calls.Load())
	}
}

type stubBatchProc struct {
	stubRawProc
	batchCalls atomic.Int32
}

func (s *stubBatchProc) ProcessBodies(_ context.Context, bodies [][]byte) error {
	s.batchCalls.Add(1)
	_ = bodies
	return nil
}

func TestTerminalRawFailureRequiresDLQ(t *testing.T) {
	opts := RawHandlerLoopOptions{Name: "test", Log: slog.Default()}
	err := terminalRawFailure(context.Background(), opts, nil, kafkago.Message{Value: []byte("x")}, errors.New("boom"), 1, "poison")
	if err == nil {
		t.Fatal("expected error when no DLQ configured")
	}
}

func TestTerminalRawFailureRecordsPostgres(t *testing.T) {
	dlq := &memRawDLQ{}
	opts := RawHandlerLoopOptions{Name: "test", DLQ: dlq, Log: slog.Default()}
	err := terminalRawFailure(context.Background(), opts, nil, kafkago.Message{
		Topic: "ostoul.positions.raw", Value: []byte("x"),
	}, apperr.Validation("bad"), 1, "poison")
	if err != nil {
		t.Fatal(err)
	}
	if dlq.puts.Load() != 1 {
		t.Fatalf("puts=%d", dlq.puts.Load())
	}
}

func TestTerminalRawFailureDoesNotCommitSignalWhenDLQFails(t *testing.T) {
	dlq := &memRawDLQ{err: errors.New("dlq down")}
	opts := RawHandlerLoopOptions{Name: "test", DLQ: dlq, Log: slog.Default()}
	err := terminalRawFailure(context.Background(), opts, nil, kafkago.Message{Value: []byte("x")}, errors.New("boom"), 3, "exhausted")
	if err == nil {
		t.Fatal("expected dlq error")
	}
}

func TestDefaultClassifyRawError(t *testing.T) {
	if !defaultClassifyRawError(apperr.Internal("x", errors.New("y"))) {
		t.Fatal("internal should retry")
	}
	if defaultClassifyRawError(apperr.NotFound("device")) {
		t.Fatal("not found should not retry")
	}
	if defaultClassifyRawError(apperr.Validation("bad")) {
		t.Fatal("validation should not retry")
	}
	if !defaultClassifyRawError(errors.New("unknown")) {
		t.Fatal("unknown should retry")
	}
}
