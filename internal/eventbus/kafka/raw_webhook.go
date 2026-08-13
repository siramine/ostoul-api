package kafka

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	kafkago "github.com/segmentio/kafka-go"
)

// RawWebhookPublisher publishes Traccar webhook bodies to a Kafka topic.
type RawWebhookPublisher struct {
	Writer *kafkago.Writer
}

// NewRawWebhookPublisher creates a publisher for ostoul.positions.raw (or similar).
func NewRawWebhookPublisher(brokers []string, topic string) *RawWebhookPublisher {
	return &RawWebhookPublisher{Writer: NewWriter(brokers, topic)}
}

// NewRawWebhookPublisherWithTimeout creates a publisher with a bounded write timeout.
func NewRawWebhookPublisherWithTimeout(brokers []string, topic string, writeTimeout time.Duration) *RawWebhookPublisher {
	return &RawWebhookPublisher{Writer: NewWriterWithTimeout(brokers, topic, writeTimeout)}
}

func (p *RawWebhookPublisher) PublishWebhook(ctx context.Context, partitionKey string, body []byte) error {
	if p == nil || p.Writer == nil {
		return nil
	}
	return PublishRaw(ctx, p.Writer, partitionKey, body)
}

func (p *RawWebhookPublisher) Close() error {
	if p == nil || p.Writer == nil {
		return nil
	}
	return p.Writer.Close()
}

// RawWebhookProcessor turns a raw Kafka body into domain side effects.
type RawWebhookProcessor interface {
	ProcessBody(ctx context.Context, body []byte) error
}

// RawWebhookBatchProcessor optionally applies many bodies in one DB TX.
type RawWebhookBatchProcessor interface {
	ProcessBodies(ctx context.Context, bodies [][]byte) error
}

// RawHandlerLoopOptions configures the durable raw webhook consumer loop.
type RawHandlerLoopOptions struct {
	Name     string
	Process  RawWebhookProcessor
	Policy   eventbus.RetryPolicy
	DLQ      DeadLetterSink
	DLQTopic string
	Brokers  []string
	Metrics  *observ.Registry
	Log      *slog.Logger
	// Classify returns whether err is retryable. Nil uses defaultClassifyRawError.
	Classify func(error) bool
	// BatchSize is max Kafka messages per apply TX (1 = legacy single-message).
	BatchSize int
	// BatchWait is how long to linger collecting messages after the first fetch.
	BatchWait time.Duration
}

// RawConsumerGroupOptions configures parallel same-group readers.
type RawConsumerGroupOptions struct {
	Brokers     []string
	Topic       string
	Group       string
	Concurrency int
	Process     RawWebhookProcessor
	Policy      eventbus.RetryPolicy
	DLQ         DeadLetterSink
	DLQTopic    string
	Metrics     *observ.Registry
	Log         *slog.Logger
	Classify    func(error) bool
	BatchSize   int
	BatchWait   time.Duration
}

// StartRawWebhookConsumers runs N same-group readers (one goroutine each).
// Per-device order is preserved via Kafka partition assignment (key = device id).
// Cancel ctx to stop fetching; Wait returns after in-flight messages finish or readers close.
func StartRawWebhookConsumers(ctx context.Context, opts RawConsumerGroupOptions) (wait func()) {
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	n := opts.Concurrency
	if n < 1 {
		n = 1
	}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		worker := i
		go func() {
			defer wg.Done()
			cons := NewConsumer(opts.Brokers, opts.Topic, opts.Group)
			defer cons.Close()
			name := opts.Group
			if n > 1 {
				name = opts.Group
			}
			_ = worker
			opts.Log.Info("raw webhook consumer started",
				"topic", opts.Topic,
				"group", opts.Group,
				"worker", worker,
				"concurrency", n,
			)
			RunRawHandlerLoop(ctx, cons, RawHandlerLoopOptions{
				Name:      name,
				Process:   opts.Process,
				Policy:    opts.Policy,
				DLQ:       opts.DLQ,
				DLQTopic:  opts.DLQTopic,
				Brokers:   opts.Brokers,
				Metrics:   opts.Metrics,
				Log:       opts.Log,
				Classify:  opts.Classify,
				BatchSize: opts.BatchSize,
				BatchWait: opts.BatchWait,
			})
		}()
	}
	return wg.Wait
}

// RunRawWebhookConsumer is a single-reader convenience wrapper.
func RunRawWebhookConsumer(
	ctx context.Context,
	brokers []string,
	topic, group string,
	proc RawWebhookProcessor,
	metrics *observ.Registry,
	log *slog.Logger,
) {
	wait := StartRawWebhookConsumers(ctx, RawConsumerGroupOptions{
		Brokers:     brokers,
		Topic:       topic,
		Group:       group,
		Concurrency: 1,
		Process:     proc,
		Policy:      eventbus.DefaultRetry(),
		Metrics:     metrics,
		Log:         log,
	})
	wait()
}

// RunRawHandlerLoop fetches, retries, DLQs, and commits messages.
// When BatchSize > 1 it micro-batches fetches to amortize Postgres commit.
// Kafka offset commit happens only after success or after durable DLQ handoff succeeds.
func RunRawHandlerLoop(ctx context.Context, cons *Consumer, opts RawHandlerLoopOptions) {
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	if opts.Name == "" {
		opts.Name = "ostoul-webhook-raw"
	}
	policy := opts.Policy
	if policy.MaxAttempts <= 0 {
		policy = eventbus.DefaultRetry()
	}
	classify := opts.Classify
	if classify == nil {
		classify = defaultClassifyRawError
	}
	batchSize := opts.BatchSize
	if batchSize < 1 {
		batchSize = 1
	}
	batchWait := opts.BatchWait
	if batchWait < 0 {
		batchWait = 0
	}

	var dlqWriter *kafkago.Writer
	if opts.DLQTopic != "" && len(opts.Brokers) > 0 {
		dlqWriter = NewWriter(opts.Brokers, opts.DLQTopic)
		defer dlqWriter.Close()
	}

	lagTicker := time.NewTicker(15 * time.Second)
	defer lagTicker.Stop()

	var inFlight atomic.Int64

	for {
		select {
		case <-ctx.Done():
			return
		case <-lagTicker.C:
			if opts.Metrics != nil {
				opts.Metrics.Set("ostoul_raw_webhook_consumer_lag", float64(cons.Lag()), map[string]string{
					"consumer": opts.Name,
				})
				opts.Metrics.Set("ostoul_raw_webhook_inflight", float64(inFlight.Load()), map[string]string{
					"consumer": opts.Name,
				})
			}
		default:
		}

		msgs, err := fetchRawBatch(ctx, cons, batchSize, batchWait)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			opts.Log.Error("raw webhook fetch", "consumer", opts.Name, "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}
		if len(msgs) == 0 {
			continue
		}

		inFlight.Add(int64(len(msgs)))
		start := time.Now()
		handleCtx := ctx
		if len(msgs) > 0 {
			handleCtx = extractKafkaContext(ctx, msgs[0].Headers)
		}
		handleCtx, span := startConsumerSpan(handleCtx, firstTopic(msgs), opts.Name)
		err = processRawBatchWithRetry(handleCtx, opts, policy, classify, msgs)
		endSpan(span, err)
		elapsed := time.Since(start).Seconds()
		inFlight.Add(-int64(len(msgs)))

		if opts.Metrics != nil {
			opts.Metrics.Observe("ostoul_raw_webhook_process_duration", elapsed, map[string]string{
				"consumer": opts.Name,
			})
			opts.Metrics.Set("ostoul_raw_webhook_fetch_batch_size", float64(len(msgs)), map[string]string{
				"consumer": opts.Name,
			})
		}

		if err != nil {
			// Fall back to per-message handling so one poison body can DLQ without
			// blocking the rest of the micro-batch.
			if len(msgs) > 1 {
				for _, msg := range msgs {
					if handleOneRawMessage(ctx, cons, opts, policy, classify, dlqWriter, msg) {
						return
					}
				}
				continue
			}
			msg := msgs[0]
			opts.Log.Error("raw webhook process exhausted",
				"consumer", opts.Name,
				"err", err,
				"key", string(msg.Key),
				"partition", msg.Partition,
				"offset", msg.Offset,
			)
			if opts.Metrics != nil {
				opts.Metrics.Inc("ostoul_raw_webhook_processed_total", map[string]string{"status": "error"})
			}
			reason := "exhausted"
			if !classify(err) {
				reason = "poison"
			}
			if dlqErr := terminalRawFailure(ctx, opts, dlqWriter, msg, err, policy.EffectiveMaxAttempts(), reason); dlqErr != nil {
				opts.Log.Error("raw webhook dlq failed; not committing",
					"consumer", opts.Name, "err", dlqErr, "key", string(msg.Key))
				if opts.Metrics != nil {
					opts.Metrics.Inc("ostoul_raw_webhook_dlq_errors_total", map[string]string{
						"consumer": opts.Name,
						"reason":   reason,
					})
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
				continue
			}
			if opts.Metrics != nil {
				opts.Metrics.Inc("ostoul_raw_webhook_dlq_total", map[string]string{
					"consumer": opts.Name,
					"reason":   reason,
				})
			}
		} else if opts.Metrics != nil {
			for range msgs {
				opts.Metrics.Inc("ostoul_raw_webhook_processed_total", map[string]string{"status": "ok"})
			}
		}

		if cErr := cons.CommitMany(ctx, msgs); cErr != nil {
			opts.Log.Error("raw webhook commit", "consumer", opts.Name, "err", cErr)
			if opts.Metrics != nil {
				opts.Metrics.Inc("ostoul_raw_webhook_commit_errors_total", map[string]string{
					"consumer": opts.Name,
				})
			}
		}
	}
}

// handleOneRawMessage processes a single message with retry/DLQ/commit.
// Returns true when the consumer loop should exit (ctx cancelled).
func handleOneRawMessage(
	ctx context.Context,
	cons *Consumer,
	opts RawHandlerLoopOptions,
	policy eventbus.RetryPolicy,
	classify func(error) bool,
	dlqWriter *kafkago.Writer,
	msg kafkago.Message,
) bool {
	err := processRawWithRetry(ctx, opts, policy, classify, [][]byte{msg.Value})
	if err == nil {
		if opts.Metrics != nil {
			opts.Metrics.Inc("ostoul_raw_webhook_processed_total", map[string]string{"status": "ok"})
		}
		if cErr := cons.Commit(ctx, msg); cErr != nil {
			opts.Log.Error("raw webhook commit", "consumer", opts.Name, "err", cErr)
			if opts.Metrics != nil {
				opts.Metrics.Inc("ostoul_raw_webhook_commit_errors_total", map[string]string{
					"consumer": opts.Name,
				})
			}
		}
		return false
	}
	opts.Log.Error("raw webhook process exhausted",
		"consumer", opts.Name,
		"err", err,
		"key", string(msg.Key),
		"partition", msg.Partition,
		"offset", msg.Offset,
	)
	if opts.Metrics != nil {
		opts.Metrics.Inc("ostoul_raw_webhook_processed_total", map[string]string{"status": "error"})
	}
	reason := "exhausted"
	if !classify(err) {
		reason = "poison"
	}
	if dlqErr := terminalRawFailure(ctx, opts, dlqWriter, msg, err, policy.EffectiveMaxAttempts(), reason); dlqErr != nil {
		opts.Log.Error("raw webhook dlq failed; not committing",
			"consumer", opts.Name, "err", dlqErr, "key", string(msg.Key))
		if opts.Metrics != nil {
			opts.Metrics.Inc("ostoul_raw_webhook_dlq_errors_total", map[string]string{
				"consumer": opts.Name,
				"reason":   reason,
			})
		}
		select {
		case <-ctx.Done():
			return true
		case <-time.After(time.Second):
		}
		return false
	}
	if opts.Metrics != nil {
		opts.Metrics.Inc("ostoul_raw_webhook_dlq_total", map[string]string{
			"consumer": opts.Name,
			"reason":   reason,
		})
	}
	if cErr := cons.Commit(ctx, msg); cErr != nil {
		opts.Log.Error("raw webhook commit", "consumer", opts.Name, "err", cErr)
		if opts.Metrics != nil {
			opts.Metrics.Inc("ostoul_raw_webhook_commit_errors_total", map[string]string{
				"consumer": opts.Name,
			})
		}
	}
	return false
}

func fetchRawBatch(ctx context.Context, cons *Consumer, batchSize int, batchWait time.Duration) ([]kafkago.Message, error) {
	msg, err := cons.Reader.FetchMessage(ctx)
	if err != nil {
		return nil, err
	}
	msgs := []kafkago.Message{msg}
	if batchSize <= 1 || batchWait <= 0 {
		return msgs, nil
	}
	deadline := time.Now().Add(batchWait)
	for len(msgs) < batchSize {
		remain := time.Until(deadline)
		if remain <= 0 {
			break
		}
		fetchCtx, cancel := context.WithTimeout(ctx, remain)
		next, ferr := cons.Reader.FetchMessage(fetchCtx)
		cancel()
		if ferr != nil {
			if errors.Is(ferr, context.DeadlineExceeded) || errors.Is(ferr, context.Canceled) {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				break
			}
			// Non-timeout fetch error after we already have messages: process what we have.
			break
		}
		msgs = append(msgs, next)
	}
	return msgs, nil
}

func processRawBatchWithRetry(
	ctx context.Context,
	opts RawHandlerLoopOptions,
	policy eventbus.RetryPolicy,
	classify func(error) bool,
	msgs []kafkago.Message,
) error {
	bodies := make([][]byte, len(msgs))
	for i := range msgs {
		bodies[i] = msgs[i].Value
	}
	return processRawWithRetry(ctx, opts, policy, classify, bodies)
}

func processRawWithRetry(
	ctx context.Context,
	opts RawHandlerLoopOptions,
	policy eventbus.RetryPolicy,
	classify func(error) bool,
	bodies [][]byte,
) error {
	if opts.Process == nil {
		return errors.New("raw webhook processor is nil")
	}
	max := policy.EffectiveMaxAttempts()
	var err error
	for attempt := 1; attempt <= max; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = applyRawBodies(ctx, opts.Process, bodies)
		if err == nil {
			return nil
		}
		if !classify(err) {
			return err // poison: no further retries
		}
		if attempt == max {
			return err
		}
		if opts.Metrics != nil {
			opts.Metrics.Inc("ostoul_raw_webhook_retry_total", map[string]string{"consumer": opts.Name})
		}
		opts.Log.Warn("raw webhook retry",
			"consumer", opts.Name,
			"attempt", attempt,
			"batch", len(bodies),
			"err", err,
		)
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

func applyRawBodies(ctx context.Context, proc RawWebhookProcessor, bodies [][]byte) error {
	if len(bodies) == 0 {
		return nil
	}
	if bp, ok := proc.(RawWebhookBatchProcessor); ok {
		return bp.ProcessBodies(ctx, bodies)
	}
	for _, body := range bodies {
		if err := proc.ProcessBody(ctx, body); err != nil {
			return err
		}
	}
	return nil
}

func terminalRawFailure(
	ctx context.Context,
	opts RawHandlerLoopOptions,
	dlqWriter *kafkago.Writer,
	msg kafkago.Message,
	reason error,
	attempts int,
	reasonLabel string,
) error {
	var first error
	if opts.DLQ != nil {
		if err := opts.DLQ.PutRaw(ctx, "", opts.Name, msg.Value, reason, attempts, msg.Topic, msg.Partition, msg.Offset); err != nil {
			first = err
			opts.Log.Error("postgres raw dlq", "consumer", opts.Name, "err", err)
		}
	}
	if dlqWriter != nil {
		key := string(msg.Key)
		if key == "" {
			key = "poison"
		}
		if err := PublishDLQ(ctx, dlqWriter, key, msg.Value, DLQHeaders{
			OriginalTopic: msg.Topic,
			Partition:     msg.Partition,
			Offset:        msg.Offset,
			Consumer:      opts.Name,
			Error:         errString(reason),
			Attempts:      attempts,
			EventType:     "raw.webhook." + reasonLabel,
		}); err != nil {
			opts.Log.Error("kafka raw dlq", "consumer", opts.Name, "err", err)
			if first == nil {
				first = err
			}
		}
	}
	// If no DLQ sinks configured, treat as failure so we do not silently drop.
	if opts.DLQ == nil && dlqWriter == nil {
		return errors.New("raw webhook dlq not configured")
	}
	return first
}

func defaultClassifyRawError(err error) bool {
	if err == nil {
		return true
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Retryable
	}
	return true
}

func firstTopic(msgs []kafkago.Message) string {
	if len(msgs) == 0 {
		return ""
	}
	return msgs[0].Topic
}
