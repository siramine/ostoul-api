package observ_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestInitTracing_EmptyEndpointNoop(t *testing.T) {
	observ.ResetTracingForTest()
	t.Cleanup(observ.ResetTracingForTest)

	shutdown := observ.InitTracing(context.Background(), "test", "", "development")
	if observ.TracingEnabled() {
		t.Fatal("expected tracing disabled when endpoint empty")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := observ.HTTPHandler("x", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	if h == nil {
		t.Fatal("handler wrap should still return handler")
	}
}

func TestInitTracing_FailOpenBadEndpoint(t *testing.T) {
	observ.ResetTracingForTest()
	t.Cleanup(observ.ResetTracingForTest)

	shutdown := observ.InitTracing(context.Background(), "test", "://bad", "development")
	defer func() { _ = shutdown(context.Background()) }()
	if observ.TracingEnabled() {
		t.Fatal("expected fail-open (tracing disabled) for bad endpoint")
	}
}

func TestHTTPHandler_WrapsWhenEnabled(t *testing.T) {
	observ.ResetTracingForTest()
	t.Cleanup(observ.ResetTracingForTest)

	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	otel.SetTracerProvider(tp)
	observ.EnableTracingForTest()

	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := observ.HTTPHandler("ostoul-api", inner)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/login", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
	_ = tp.ForceFlush(context.Background())
	if len(exp.GetSpans()) == 0 {
		t.Fatal("expected otelhttp server span")
	}
}

func TestHTTPMiddleware_CorrelatesOTelTraceID(t *testing.T) {
	observ.ResetTracingForTest()
	t.Cleanup(observ.ResetTracingForTest)

	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	otel.SetTracerProvider(tp)

	reg := observ.NewRegistry("test")
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if observ.TraceIDFromContext(r.Context()) == "" {
			t.Error("missing X-Trace-Id context")
		}
		w.WriteHeader(http.StatusNoContent)
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, sp := observ.Tracer("test").Start(r.Context(), "http.server")
		defer sp.End()
		observ.HTTPMiddleware(reg, inner).ServeHTTP(w, r.WithContext(ctx))
	})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/login", nil))
	tid := rec.Header().Get("X-Trace-Id")
	if tid == "" {
		t.Fatal("expected X-Trace-Id response header")
	}
	if len(tid) != 32 {
		t.Fatalf("expected 32-char hex otel trace id, got %q", tid)
	}
}
