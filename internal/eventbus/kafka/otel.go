package kafka

import (
	"context"

	"github.com/ostoul/ostoul-api/internal/platform/observ"
	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "github.com/ostoul/ostoul-api/internal/eventbus/kafka"

// kafkaHeaderCarrier adapts segmentio kafka headers to the OTel TextMapCarrier.
type kafkaHeaderCarrier []kafkago.Header

func (c *kafkaHeaderCarrier) Get(key string) string {
	for _, h := range *c {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func (c *kafkaHeaderCarrier) Set(key, val string) {
	for i := range *c {
		if (*c)[i].Key == key {
			(*c)[i].Value = []byte(val)
			return
		}
	}
	*c = append(*c, kafkago.Header{Key: key, Value: []byte(val)})
}

func (c *kafkaHeaderCarrier) Keys() []string {
	keys := make([]string, len(*c))
	for i, h := range *c {
		keys[i] = h.Key
	}
	return keys
}

func injectKafkaHeaders(ctx context.Context, headers *[]kafkago.Header) {
	if !observ.TracingEnabled() || headers == nil {
		return
	}
	carrier := kafkaHeaderCarrier(*headers)
	otel.GetTextMapPropagator().Inject(ctx, &carrier)
	*headers = []kafkago.Header(carrier)
}

func extractKafkaContext(ctx context.Context, headers []kafkago.Header) context.Context {
	if !observ.TracingEnabled() || len(headers) == 0 {
		return ctx
	}
	carrier := kafkaHeaderCarrier(headers)
	return otel.GetTextMapPropagator().Extract(ctx, &carrier)
}

func startProducerSpan(ctx context.Context, topic string) (context.Context, trace.Span) {
	if !observ.TracingEnabled() {
		return ctx, trace.SpanFromContext(ctx)
	}
	return observ.Tracer(tracerName).Start(ctx, "kafka.publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			semconv.MessagingSystemKafka,
			attribute.String("messaging.destination.name", topic),
			attribute.String("messaging.operation", "publish"),
		),
	)
}

func startConsumerSpan(ctx context.Context, topic, consumer string) (context.Context, trace.Span) {
	if !observ.TracingEnabled() {
		return ctx, trace.SpanFromContext(ctx)
	}
	attrs := []attribute.KeyValue{
		semconv.MessagingSystemKafka,
		attribute.String("messaging.destination.name", topic),
		attribute.String("messaging.operation", "receive"),
	}
	if consumer != "" {
		attrs = append(attrs, attribute.String("messaging.kafka.consumer.group", consumer))
	}
	return observ.Tracer(tracerName).Start(ctx, "kafka.consume",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attrs...),
	)
}

func endSpan(span trace.Span, err error) {
	if span == nil {
		return
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}
