package observ_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ostoul/ostoul-api/internal/platform/observ"
)

func TestObserve_EmitsHistogramBuckets(t *testing.T) {
	r := observ.NewRegistry("test")
	r.Observe("ostoul_demo_duration", 0.04, map[string]string{"stage": "x"})
	rec := httptest.NewRecorder()
	r.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "ostoul_demo_duration_bucket") {
		t.Fatalf("missing histogram buckets: %s", body)
	}
	if !strings.Contains(body, `le="0.05"`) {
		t.Fatalf("missing le bucket: %s", body)
	}
	if !strings.Contains(body, "ostoul_demo_duration_ms_sum") {
		t.Fatalf("missing legacy summary: %s", body)
	}
}
