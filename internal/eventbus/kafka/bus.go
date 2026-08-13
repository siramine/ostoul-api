package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/ids"
	kafkago "github.com/segmentio/kafka-go"
)

// Bus publishes envelopes to Kafka. Subscribe is a no-op; use Consumer in workers.
type Bus struct {
	Writer *kafkago.Writer
	Topic  string
}

func NewProducer(brokers []string, topic string) *Bus {
	return &Bus{
		Topic:  topic,
		Writer: NewWriter(brokers, topic),
	}
}

func (b *Bus) Publish(ctx context.Context, evt eventbus.Envelope) error {
	if evt.ID == "" {
		evt.ID = ids.New("evt")
	}
	if evt.OccurredAt.IsZero() {
		evt.OccurredAt = time.Now().UTC()
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return PublishRaw(ctx, b.Writer, eventbus.PartitionKey(evt), raw)
}

func (b *Bus) Subscribe(eventbus.Subscription) error { return nil }

func (b *Bus) Close(ctx context.Context) error {
	return b.Writer.Close()
}

// DecodeError is returned when a Kafka message cannot be unmarshaled into an Envelope.
// The underlying Message is still available so the worker can DLQ and commit.
type DecodeError struct {
	Err error
	Msg kafkago.Message
}

func (e *DecodeError) Error() string {
	if e == nil || e.Err == nil {
		return "kafka decode error"
	}
	return "kafka decode: " + e.Err.Error()
}

func (e *DecodeError) Unwrap() error { return e.Err }

// AsDecodeError extracts DecodeError from err.
func AsDecodeError(err error) (*DecodeError, bool) {
	var de *DecodeError
	ok := errors.As(err, &de)
	return de, ok
}

// Consumer reads envelopes for a consumer group.
type Consumer struct {
	Reader *kafkago.Reader
}

func NewConsumer(brokers []string, topic, group string) *Consumer {
	return &Consumer{
		Reader: kafkago.NewReader(kafkago.ReaderConfig{
			Brokers:  brokers,
			Topic:    topic,
			GroupID:  group,
			MinBytes: 1,
			MaxBytes: 10e6,
			MaxWait:  time.Second,
		}),
	}
}

func (c *Consumer) Fetch(ctx context.Context) (eventbus.Envelope, kafkago.Message, error) {
	msg, err := c.Reader.FetchMessage(ctx)
	if err != nil {
		return eventbus.Envelope{}, msg, err
	}
	var evt eventbus.Envelope
	if err := json.Unmarshal(msg.Value, &evt); err != nil {
		return eventbus.Envelope{}, msg, &DecodeError{Err: err, Msg: msg}
	}
	return evt, msg, nil
}

func (c *Consumer) Commit(ctx context.Context, msg kafkago.Message) error {
	return c.Reader.CommitMessages(ctx, msg)
}

// CommitMany commits multiple messages' offsets (highest per partition wins).
func (c *Consumer) CommitMany(ctx context.Context, msgs []kafkago.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	return c.Reader.CommitMessages(ctx, msgs...)
}

func (c *Consumer) Close() error { return c.Reader.Close() }

// Lag returns the consumer group's approximate lag from kafka-go stats.
func (c *Consumer) Lag() int64 {
	if c == nil || c.Reader == nil {
		return 0
	}
	return c.Reader.Stats().Lag
}

// PublishRaw publishes pre-encoded outbox payload bytes.
func PublishRaw(ctx context.Context, writer *kafkago.Writer, key string, payload []byte) error {
	if key == "" {
		key = "unknown"
	}
	topic := ""
	if writer != nil {
		topic = writer.Topic
	}
	ctx, span := startProducerSpan(ctx, topic)
	headers := []kafkago.Header{}
	injectKafkaHeaders(ctx, &headers)
	err := writer.WriteMessages(ctx, kafkago.Message{
		Key:     []byte(key),
		Value:   payload,
		Headers: headers,
		Time:    time.Now().UTC(),
	})
	endSpan(span, err)
	return err
}

// PublishRawBatch publishes many pre-encoded outbox payloads in one WriteMessages call.
func PublishRawBatch(ctx context.Context, writer *kafkago.Writer, msgs []kafkago.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	topic := ""
	if writer != nil {
		topic = writer.Topic
	}
	ctx, span := startProducerSpan(ctx, topic)
	for i := range msgs {
		headers := append([]kafkago.Header(nil), msgs[i].Headers...)
		injectKafkaHeaders(ctx, &headers)
		msgs[i].Headers = headers
	}
	err := writer.WriteMessages(ctx, msgs...)
	endSpan(span, err)
	return err
}

// RawMessage builds a keyed Kafka message for outbox relay.
func RawMessage(key string, payload []byte) kafkago.Message {
	if key == "" {
		key = "unknown"
	}
	return kafkago.Message{
		Key:   []byte(key),
		Value: payload,
		Time:  time.Now().UTC(),
	}
}

// DLQHeaders are metadata attached to Kafka DLQ messages.
type DLQHeaders struct {
	OriginalTopic string
	Partition     int
	Offset        int64
	Consumer      string
	Error         string
	Attempts      int
	TenantID      string
	EventType     string
}

// PublishDLQ writes a failed envelope (or raw bytes) to the broker DLQ topic.
func PublishDLQ(ctx context.Context, writer *kafkago.Writer, key string, payload []byte, h DLQHeaders) error {
	if writer == nil {
		return fmt.Errorf("dlq writer is nil")
	}
	headers := []kafkago.Header{
		{Key: "ostoul-original-topic", Value: []byte(h.OriginalTopic)},
		{Key: "ostoul-partition", Value: []byte(strconv.Itoa(h.Partition))},
		{Key: "ostoul-offset", Value: []byte(strconv.FormatInt(h.Offset, 10))},
		{Key: "ostoul-consumer", Value: []byte(h.Consumer)},
		{Key: "ostoul-error", Value: []byte(h.Error)},
		{Key: "ostoul-attempts", Value: []byte(strconv.Itoa(h.Attempts))},
		{Key: "ostoul-tenant-id", Value: []byte(h.TenantID)},
		{Key: "ostoul-event-type", Value: []byte(h.EventType)},
	}
	if key == "" {
		key = "unknown"
	}
	return writer.WriteMessages(ctx, kafkago.Message{
		Key:     []byte(key),
		Value:   payload,
		Headers: headers,
		Time:    time.Now().UTC(),
	})
}

func NewWriter(brokers []string, topic string) *kafkago.Writer {
	return NewWriterWithTimeout(brokers, topic, 10*time.Second)
}

// NewWriterWithTimeout creates a sync Kafka writer with a bounded write deadline.
func NewWriterWithTimeout(brokers []string, topic string, writeTimeout time.Duration) *kafkago.Writer {
	if writeTimeout <= 0 {
		writeTimeout = 10 * time.Second
	}
	return &kafkago.Writer{
		Addr:         kafkago.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafkago.Hash{},
		RequiredAcks: kafkago.RequireOne,
		Async:        false,
		// Ingest publishes whole claim batches via WriteMessages; match claim size.
		BatchSize:    500,
		BatchTimeout: 5 * time.Millisecond,
		WriteTimeout: writeTimeout,
	}
}
