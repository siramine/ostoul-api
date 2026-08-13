package kafka

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	kafkago "github.com/segmentio/kafka-go"
)

// DeadLetterSink writes failed events after retries are exhausted.
type DeadLetterSink interface {
	PutWithCoords(ctx context.Context, evt eventbus.Envelope, reason error, attempts int, consumer, topic string, partition int, offset int64) error
	PutRaw(ctx context.Context, tenantID, consumer string, payload []byte, reason error, attempts int, topic string, partition int, offset int64) error
}

// HandlerLoopOptions configures a durable consumer loop.
type HandlerLoopOptions struct {
	Name     string
	Accept   map[eventbus.Type]struct{}
	Handle   func(context.Context, eventbus.Envelope) error
	Policy   eventbus.RetryPolicy
	DLQ      DeadLetterSink
	DLQTopic string
	Brokers  []string
	Metrics  *observ.Registry
	Log      *slog.Logger
}

// RunHandlerLoop fetches, retries, DLQs, and commits for one consumer group.
func RunHandlerLoop(ctx context.Context, cons *Consumer, opts HandlerLoopOptions) {
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	policy := opts.Policy
	if policy.MaxAttempts <= 0 {
		policy = eventbus.DefaultRetry()
	}

	var dlqWriter *kafkago.Writer
	if opts.DLQTopic != "" && len(opts.Brokers) > 0 {
		dlqWriter = NewWriter(opts.Brokers, opts.DLQTopic)
		defer dlqWriter.Close()
	}

	lagTicker := time.NewTicker(15 * time.Second)
	defer lagTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-lagTicker.C:
			if opts.Metrics != nil {
				opts.Metrics.Set("ostoul_worker_consumer_lag", float64(cons.Lag()), map[string]string{
					"consumer": opts.Name,
				})
			}
		default:
		}

		evt, msg, err := cons.Fetch(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if de, ok := AsDecodeError(err); ok {
				opts.Log.Error("decode", "consumer", opts.Name, "err", de.Err)
				_ = terminalPoison(ctx, opts, dlqWriter, de.Msg, de.Err)
				if cErr := cons.Commit(ctx, de.Msg); cErr != nil {
					opts.Log.Error("commit poison", "consumer", opts.Name, "err", cErr)
				}
				continue
			}
			opts.Log.Error("fetch", "consumer", opts.Name, "err", err)
			continue
		}

		handleCtx := extractKafkaContext(ctx, msg.Headers)
		handleCtx, span := startConsumerSpan(handleCtx, msg.Topic, opts.Name)
		if tid := observ.TraceIDFromSpan(handleCtx); tid != "" {
			handleCtx = observ.WithTraceID(handleCtx, tid)
			if evt.TraceID == "" {
				evt.TraceID = tid
			}
		}

		if evt.Type != "" {
			if _, ok := opts.Accept[evt.Type]; !ok {
				endSpan(span, nil)
				_ = cons.Commit(ctx, msg)
				continue
			}
		}

		start := time.Now()
		err = runWithRetry(handleCtx, opts, policy, evt)
		endSpan(span, err)
		if opts.Metrics != nil {
			opts.Metrics.Observe("ostoul_worker_handler_duration", time.Since(start).Seconds(), map[string]string{
				"consumer": opts.Name,
			})
		}

		if err != nil {
			opts.Log.Error("handle exhausted retries",
				"consumer", opts.Name,
				"err", err,
				"traceId", evt.TraceID,
				"attempts", policy.EffectiveMaxAttempts(),
			)
			_ = terminalFailure(ctx, opts, dlqWriter, evt, msg, err, policy.EffectiveMaxAttempts())
			if opts.Metrics != nil {
				opts.Metrics.Inc("ostoul_worker_handle_errors_total", map[string]string{"consumer": opts.Name})
				opts.Metrics.Inc("ostoul_worker_dlq_total", map[string]string{"consumer": opts.Name})
			}
		} else if opts.Metrics != nil {
			opts.Metrics.Inc("ostoul_worker_handle_success_total", map[string]string{"consumer": opts.Name})
		}

		if cErr := cons.Commit(ctx, msg); cErr != nil {
			opts.Log.Error("commit", "consumer", opts.Name, "err", cErr)
		}
	}
}

func runWithRetry(ctx context.Context, opts HandlerLoopOptions, policy eventbus.RetryPolicy, evt eventbus.Envelope) error {
	max := policy.EffectiveMaxAttempts()
	var err error
	for attempt := 1; attempt <= max; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = opts.Handle(ctx, evt)
		if err == nil {
			return nil
		}
		if attempt == max {
			return err
		}
		if opts.Metrics != nil {
			opts.Metrics.Inc("ostoul_worker_retry_total", map[string]string{"consumer": opts.Name})
		}
		opts.Log.Warn("handle retry", "consumer", opts.Name, "attempt", attempt, "err", err, "traceId", evt.TraceID)
		delay := policy.Delay(attempt)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return err
}

func terminalFailure(ctx context.Context, opts HandlerLoopOptions, dlqWriter *kafkago.Writer, evt eventbus.Envelope, msg kafkago.Message, reason error, attempts int) error {
	var first error
	if opts.DLQ != nil {
		if err := opts.DLQ.PutWithCoords(ctx, evt, reason, attempts, opts.Name, msg.Topic, msg.Partition, msg.Offset); err != nil {
			first = err
			opts.Log.Error("postgres dlq", "consumer", opts.Name, "err", err)
		}
	}
	if dlqWriter != nil {
		raw, _ := json.Marshal(evt)
		if err := PublishDLQ(ctx, dlqWriter, eventbus.PartitionKey(evt), raw, DLQHeaders{
			OriginalTopic: msg.Topic,
			Partition:     msg.Partition,
			Offset:        msg.Offset,
			Consumer:      opts.Name,
			Error:         errString(reason),
			Attempts:      attempts,
			TenantID:      evt.TenantID,
			EventType:     string(evt.Type),
		}); err != nil {
			opts.Log.Error("kafka dlq", "consumer", opts.Name, "err", err)
			if first == nil {
				first = err
			}
		}
	}
	return first
}

func terminalPoison(ctx context.Context, opts HandlerLoopOptions, dlqWriter *kafkago.Writer, msg kafkago.Message, reason error) error {
	var first error
	if opts.DLQ != nil {
		if err := opts.DLQ.PutRaw(ctx, "", opts.Name, msg.Value, reason, 1, msg.Topic, msg.Partition, msg.Offset); err != nil {
			first = err
			opts.Log.Error("postgres poison dlq", "consumer", opts.Name, "err", err)
		}
	}
	if dlqWriter != nil {
		if err := PublishDLQ(ctx, dlqWriter, "poison", msg.Value, DLQHeaders{
			OriginalTopic: msg.Topic,
			Partition:     msg.Partition,
			Offset:        msg.Offset,
			Consumer:      opts.Name,
			Error:         errString(reason),
			Attempts:      1,
			EventType:     "poison.decode",
		}); err != nil {
			opts.Log.Error("kafka poison dlq", "consumer", opts.Name, "err", err)
			if first == nil {
				first = err
			}
		}
	}
	return first
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
