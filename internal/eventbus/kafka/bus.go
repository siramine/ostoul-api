package kafka

import (
	"context"
	"encoding/json"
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
		Topic: topic,
		Writer: &kafkago.Writer{
			Addr:         kafkago.TCP(brokers...),
			Topic:        topic,
			Balancer:     &kafkago.Hash{},
			RequiredAcks: kafkago.RequireOne,
			Async:        false,
		},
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
	key := evt.TenantID
	if key == "" {
		key = evt.ID
	}
	return b.Writer.WriteMessages(ctx, kafkago.Message{
		Key:   []byte(key),
		Value: raw,
		Time:  time.Now().UTC(),
	})
}

func (b *Bus) Subscribe(eventbus.Subscription) error { return nil }

func (b *Bus) Close(ctx context.Context) error {
	return b.Writer.Close()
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
		return eventbus.Envelope{}, msg, err
	}
	return evt, msg, nil
}

func (c *Consumer) Commit(ctx context.Context, msg kafkago.Message) error {
	return c.Reader.CommitMessages(ctx, msg)
}

func (c *Consumer) Close() error { return c.Reader.Close() }

// PublishRaw publishes pre-encoded outbox payload bytes.
func PublishRaw(ctx context.Context, writer *kafkago.Writer, key string, payload []byte) error {
	return writer.WriteMessages(ctx, kafkago.Message{
		Key:   []byte(key),
		Value: payload,
		Time:  time.Now().UTC(),
	})
}

func NewWriter(brokers []string, topic string) *kafkago.Writer {
	return &kafkago.Writer{
		Addr:         kafkago.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafkago.Hash{},
		RequiredAcks: kafkago.RequireOne,
	}
}
