package worker_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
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
		nextAt     time.Time
	}
}

func (m *memStore) ClaimPending(context.Context, int) ([]webhooks.PendingClaim, error) {
	out := m.claims
	m.claims = nil
	return out, nil
}
func (m *memStore) MarkResult(_ context.Context, id, status string, httpStatus int, _ string, nextAttemptAt time.Time) error {
	m.marked = append(m.marked, struct {
		id, status string
		code       int
		nextAt     time.Time
	}{id, status, httpStatus, nextAttemptAt})
	return nil
}
func (m *memStore) BumpWebhookStats(context.Context, string, bool) error { return nil }
func (m *memStore) ListByWebhook(context.Context, string, string, int) ([]webhooks.Delivery, error) {
	return nil, nil
}

func TestDeliveryWorkerPosts(t *testing.T) {
	var hits atomic.Int32
	var gotSig string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("X-Ostoul-Event") != "geofence.entered" {
			t.Errorf("event header %q", r.Header.Get("X-Ostoul-Event"))
		}
		gotSig = r.Header.Get("X-Ostoul-Signature")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	secret := "whsec_test"
	body := json.RawMessage(`{"ok":true}`)
	store := &memStore{claims: []webhooks.PendingClaim{{
		Delivery: webhooks.Delivery{
			ID: "whd_1", WebhookID: "wh_1", Event: "geofence.entered",
			Payload: body,
		},
		Endpoint:      srv.URL,
		SigningSecret: secret,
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
			want := worker.SignBody(secret, body)
			if gotSig != want {
				t.Fatalf("signature got %q want %q", gotSig, want)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for delivery")
}

func TestSignBody(t *testing.T) {
	body := []byte(`{"a":1}`)
	secret := "s3cret"
	got := worker.SignBody(secret, body)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestRetryDelay(t *testing.T) {
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{4, 8 * time.Second},
		{5, 16 * time.Second},
		{6, 30 * time.Second}, // capped
		{0, time.Second},      // clamped to 1
	}
	for _, tc := range cases {
		if got := worker.RetryDelay(tc.attempt); got != tc.want {
			t.Fatalf("attempt %d: got %v want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestDeliveryWorkerBackoffOnRetry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	store := &memStore{claims: []webhooks.PendingClaim{{
		Delivery: webhooks.Delivery{
			ID: "whd_2", WebhookID: "wh_1", Event: "alert.fired", Attempts: 0,
			Payload: json.RawMessage(`{}`),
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
		if len(store.marked) > 0 {
			m := store.marked[0]
			if m.status != "pending" {
				t.Fatalf("want pending retry, got %+v", m)
			}
			if m.nextAt.IsZero() || !m.nextAt.After(time.Now().UTC().Add(-time.Second)) {
				t.Fatalf("expected future nextAttemptAt, got %v", m.nextAt)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for retry mark")
}
