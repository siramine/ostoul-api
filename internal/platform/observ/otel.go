package observ

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

var tracingEnabled atomic.Bool

// TracingEnabled reports whether an OTLP TracerProvider was successfully installed.
func TracingEnabled() bool {
	return tracingEnabled.Load()
}

// InitTracing installs a global TracerProvider exporting via OTLP/HTTP when endpoint is set.
// Empty endpoint → no-op (D11). Bad endpoint → fail-open: log and continue without traces.
// Returned shutdown flushes exporters; safe to call when tracing was not enabled.
func InitTracing(ctx context.Context, serviceName, endpoint, env string) (shutdown func(context.Context) error) {
	noop := func(context.Context) error { return nil }
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return noop
	}
	if serviceName == "" {
		serviceName = "ostoul"
	}
	if err := validateOTelEndpoint(endpoint); err != nil {
		slog.Error("otel endpoint invalid; continuing without traces", "err", err, "endpoint", endpoint)
		return noop
	}

	exp, err := newOTLPHTTPExporter(ctx, endpoint)
	if err != nil {
		slog.Error("otel exporter init failed; continuing without traces", "err", err, "endpoint", endpoint)
		return noop
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
			semconv.DeploymentEnvironment(envOrDev(env)),
		),
	)
	if err != nil {
		slog.Error("otel resource init failed; continuing without traces", "err", err)
		_ = exp.Shutdown(ctx)
		return noop
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	tracingEnabled.Store(true)
	slog.Info("otel tracing enabled", "endpoint", endpoint, "service", serviceName)

	return func(shutdownCtx context.Context) error {
		tracingEnabled.Store(false)
		err := tp.Shutdown(shutdownCtx)
		if err != nil {
			slog.Error("otel shutdown", "err", err)
		}
		return err
	}
}

func envOrDev(env string) string {
	env = strings.TrimSpace(env)
	if env == "" {
		return "development"
	}
	return env
}

func validateOTelEndpoint(endpoint string) error {
	if strings.Contains(endpoint, "://") {
		u, err := url.Parse(endpoint)
		if err != nil {
			return err
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("scheme must be http or https")
		}
		if u.Host == "" {
			return fmt.Errorf("missing host")
		}
		return nil
	}
	// host:port (OTLP insecure)
	host, port, ok := strings.Cut(endpoint, ":")
	if !ok || host == "" || port == "" {
		return fmt.Errorf("expected host:port or http(s):// URL")
	}
	return nil
}

func newOTLPHTTPExporter(ctx context.Context, endpoint string) (sdktrace.SpanExporter, error) {
	opts := []otlptracehttp.Option{}
	if strings.Contains(endpoint, "://") {
		opts = append(opts, otlptracehttp.WithEndpointURL(endpoint))
	} else {
		opts = append(opts, otlptracehttp.WithEndpoint(endpoint), otlptracehttp.WithInsecure())
	}
	return otlptracehttp.New(ctx, opts...)
}

// HTTPHandler wraps h with otelhttp when tracing is enabled; otherwise returns h unchanged.
func HTTPHandler(operation string, h http.Handler) http.Handler {
	if !TracingEnabled() || h == nil {
		return h
	}
	if operation == "" {
		operation = "http.server"
	}
	return otelhttp.NewHandler(h, operation,
		otelhttp.WithFilter(func(r *http.Request) bool {
			path := r.URL.Path
			return path != "/metrics" && path != "/health" && path != "/ready"
		}),
	)
}

// Tracer returns the named tracer (noop-safe when tracing disabled).
func Tracer(name string) trace.Tracer {
	if name == "" {
		name = "ostoul"
	}
	return otel.Tracer(name)
}

// TraceIDFromSpan returns the hex trace id from ctx when a recording span is present.
func TraceIDFromSpan(ctx context.Context) string {
	sc := trace.SpanFromContext(ctx).SpanContext()
	if !sc.IsValid() {
		return ""
	}
	return sc.TraceID().String()
}

// ResetTracingForTest clears the enabled flag and installs a noop provider (unit tests only).
func ResetTracingForTest() {
	tracingEnabled.Store(false)
	otel.SetTracerProvider(noop.NewTracerProvider())
}

// EnableTracingForTest marks tracing enabled without an OTLP exporter (unit tests only).
func EnableTracingForTest() {
	tracingEnabled.Store(true)
}
