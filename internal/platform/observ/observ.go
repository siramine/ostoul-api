package observ

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type ctxKey struct{}

// TraceIDFromContext returns the request/event trace id if present.
func TraceIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxKey{}).(string)
	return v
}

// WithTraceID stores a trace id on the context.
func WithTraceID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, id)
}

// NewTraceID returns a 16-byte hex trace id.
func NewTraceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// DefaultDurationBuckets are Prometheus-style upper bounds in seconds.
var DefaultDurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type histSample struct {
	sum     *atomic.Uint64 // milliseconds
	count   *atomic.Int64
	buckets []*atomic.Uint64 // cumulative counts per DefaultDurationBuckets
}

// Registry holds process-local Prometheus-style counters, gauges, and histograms.
type Registry struct {
	service  string
	mu       sync.Mutex
	counters map[string]*atomic.Int64
	gauges   map[string]*atomic.Uint64 // float bits via math.Float64bits
	hists    map[string]*histSample
}

// NewRegistry creates a metrics registry labeled with service name.
func NewRegistry(service string) *Registry {
	return &Registry{
		service:  service,
		counters: map[string]*atomic.Int64{},
		gauges:   map[string]*atomic.Uint64{},
		hists:    map[string]*histSample{},
	}
}

func (r *Registry) key(name string, labels map[string]string) string {
	parts := make([]string, 0, len(labels)+1)
	parts = append(parts, name)
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, k+"="+labels[k])
	}
	return strings.Join(parts, "|")
}

// Inc increments a counter.
func (r *Registry) Inc(name string, labels map[string]string) {
	r.Add(name, 1, labels)
}

// Add increments a counter by delta (no-op when delta <= 0 or r is nil).
func (r *Registry) Add(name string, delta int64, labels map[string]string) {
	if r == nil || delta <= 0 {
		return
	}
	k := r.key(name, labels)
	r.mu.Lock()
	c, ok := r.counters[k]
	if !ok {
		c = &atomic.Int64{}
		r.counters[k] = c
	}
	r.mu.Unlock()
	c.Add(delta)
}

// Set records a gauge value.
func (r *Registry) Set(name string, value float64, labels map[string]string) {
	if r == nil {
		return
	}
	k := r.key(name, labels)
	r.mu.Lock()
	g, ok := r.gauges[k]
	if !ok {
		g = &atomic.Uint64{}
		r.gauges[k] = g
	}
	r.mu.Unlock()
	g.Store(math.Float64bits(value))
}

// Observe records a duration sample (seconds) into a Prometheus histogram + legacy ms summary.
func (r *Registry) Observe(name string, seconds float64, labels map[string]string) {
	if r == nil {
		return
	}
	if seconds < 0 {
		seconds = 0
	}
	k := r.key(name, labels)
	ms := uint64(seconds * 1000)
	r.mu.Lock()
	h, ok := r.hists[k]
	if !ok {
		h = &histSample{
			sum:     &atomic.Uint64{},
			count:   &atomic.Int64{},
			buckets: make([]*atomic.Uint64, len(DefaultDurationBuckets)),
		}
		for i := range h.buckets {
			h.buckets[i] = &atomic.Uint64{}
		}
		r.hists[k] = h
	}
	r.mu.Unlock()
	h.sum.Add(ms)
	h.count.Add(1)
	for i, bound := range DefaultDurationBuckets {
		if seconds <= bound {
			h.buckets[i].Add(1)
		}
	}
}

// Handler serves Prometheus text exposition.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		if r == nil {
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		fmt.Fprintf(w, "# HELP ostoul_info Service info\n# TYPE ostoul_info gauge\nostoul_info{service=%q} 1\n", r.service)
		for k, c := range r.counters {
			name, labelStr := splitKey(k)
			fmt.Fprintf(w, "# TYPE %s counter\n%s%s %d\n", name, name, labelStr, c.Load())
		}
		for k, g := range r.gauges {
			name, labelStr := splitKey(k)
			fmt.Fprintf(w, "# TYPE %s gauge\n%s%s %g\n", name, name, labelStr, math.Float64frombits(g.Load()))
		}
		for k, h := range r.hists {
			name, labelStr := splitKey(k)
			// Legacy summary (ms) for existing dashboards/scripts.
			fmt.Fprintf(w, "# TYPE %s_ms summary\n%s_ms_sum%s %d\n%s_ms_count%s %d\n",
				name, name, labelStr, h.sum.Load(), name, labelStr, h.count.Load())
			// Standard histogram in seconds (buckets already store cumulative counts).
			fmt.Fprintf(w, "# TYPE %s histogram\n", name)
			for i, bound := range DefaultDurationBuckets {
				fmt.Fprintf(w, "%s_bucket%s %d\n", name, histLabels(labelStr, formatLe(bound)), h.buckets[i].Load())
			}
			fmt.Fprintf(w, "%s_bucket%s %d\n", name, histLabels(labelStr, "+Inf"), h.count.Load())
			fmt.Fprintf(w, "%s_sum%s %g\n", name, labelStr, float64(h.sum.Load())/1000.0)
			fmt.Fprintf(w, "%s_count%s %d\n", name, labelStr, h.count.Load())
		}
	})
}

func formatLe(v float64) string {
	return fmt.Sprintf("%g", v)
}

func histLabels(labelStr, le string) string {
	inner := strings.TrimPrefix(strings.TrimSuffix(labelStr, "}"), "{")
	if inner == "" {
		return fmt.Sprintf("{le=%q}", le)
	}
	return fmt.Sprintf("{%s,le=%q}", inner, le)
}

func splitKey(k string) (name, labelStr string) {
	parts := strings.Split(k, "|")
	name = parts[0]
	if len(parts) == 1 {
		return name, ""
	}
	labels := make([]string, 0, len(parts)-1)
	for _, p := range parts[1:] {
		kk, vv, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		labels = append(labels, fmt.Sprintf("%s=%q", kk, vv))
	}
	return name, "{" + strings.Join(labels, ",") + "}"
}

// HTTPMiddleware adds trace ids and records request latency/status metrics.
// When OTel is active and the request already has a span (via HTTPHandler),
// X-Trace-Id is correlated to the W3C trace id.
func HTTPMiddleware(reg *Registry, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		tid := r.Header.Get("X-Trace-Id")
		if tid == "" {
			if otelID := TraceIDFromSpan(r.Context()); otelID != "" {
				tid = otelID
			} else {
				tid = NewTraceID()
			}
		}
		w.Header().Set("X-Trace-Id", tid)
		ctx := WithTraceID(r.Context(), tid)
		rw := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rw, r.WithContext(ctx))
		reg.Inc("ostoul_http_requests_total", map[string]string{
			"method": r.Method,
			"code":   fmt.Sprintf("%d", rw.status),
		})
		reg.Observe("ostoul_http_request_duration", time.Since(start).Seconds(), map[string]string{
			"method": r.Method,
		})
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Flush forwards SSE flushes through the metrics wrapper.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack forwards WebSocket upgrades through the metrics wrapper.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("response writer does not support hijacking")
	}
	return h.Hijack()
}

// Unwrap exposes the underlying writer for http.ResponseController.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

// ServeMetrics starts a small HTTP server exposing /metrics (for ingest/worker).
func ServeMetrics(ctx context.Context, addr string, reg *Registry) error {
	if addr == "" || reg == nil {
		return nil
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", reg.Handler())
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	err := srv.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
