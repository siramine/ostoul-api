package worker_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/webhooks"
	"github.com/ostoul/ostoul-api/internal/webhooks/worker"
)

type memStore struct {
	claims []webhooks.PendingClaim
	marked []struct {
		id, status string
		code       int
	}
}

func (m *memStore) ClaimPending(context.Context, int) ([]webhooks.PendingClaim, error) {
	out := m.claims
	m.claims = nil
	return out, nil
}
func (m *memStore) MarkResult(_ context.Context, id, status string, httpStatus int, _ string) error {
	m.marked = append(m.marked, struct {
		id, status string
		code       int
	}{id, status, httpStatus})
	return nil
}
func (m *memStore) BumpWebhookStats(context.Context, string, bool) error { return nil }
func (m *memStore) ListByWebhook(context.Context, string, string, int) ([]webhooks.Delivery, error) {
	return nil, nil
}

func TestDeliveryWorkerPosts(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("X-Ostoul-Event") != "geofence.entered" {
			t.Errorf("event header %q", r.Header.Get("X-Ostoul-Event"))
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	store := &memStore{claims: []webhooks.PendingClaim{{
		Delivery: webhooks.Delivery{
			ID: "whd_1", WebhookID: "wh_1", Event: "geofence.entered",
			Payload: json.RawMessage(`{"ok":true}`),
		},
		Endpoint: srv.URL,
	}}}
	dw := &worker.DeliveryWorker{
		Store:  store,
		Client: srv.Client(),
		Every:  50 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go dw.Run(ctx)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if hits.Load() > 0 && len(store.marked) > 0 {
			if store.marked[0].status != "success" {
				t.Fatalf("status %+v", store.marked[0])
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for delivery")
}
