package traccar_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/ostoul/ostoul-api/internal/traccar"
)

func TestEnsureDevice_LooksUpByUniqueID(t *testing.T) {
	var unfilteredGets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/devices" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("uniqueId") == "" {
				unfilteredGets.Add(1)
				_, _ = w.Write([]byte(`[{"id":1,"uniqueId":"other"},{"id":2,"uniqueId":"imei-42"}]`))
				return
			}
			if got := r.URL.Query().Get("uniqueId"); got != "imei-42" {
				t.Fatalf("uniqueId=%q", got)
			}
			_, _ = w.Write([]byte(`[{"id":2,"uniqueId":"imei-42"}]`))
		default:
			t.Fatalf("unexpected %s", r.Method)
		}
	}))
	defer srv.Close()

	c := traccar.NewHTTPDeviceClient(srv.URL, "tok")
	id, err := c.EnsureDevice(context.Background(), "imei-42", "serial")
	if err != nil {
		t.Fatal(err)
	}
	if id != "2" {
		t.Fatalf("id=%q", id)
	}
	if unfilteredGets.Load() != 0 {
		t.Fatalf("expected filtered lookup, got %d unfiltered GETs", unfilteredGets.Load())
	}
}

func TestEnsureDevice_CreatesWhenMissing(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/devices" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("uniqueId") != "new-imei" {
				t.Fatalf("uniqueId=%q", r.URL.Query().Get("uniqueId"))
			}
			_, _ = w.Write([]byte(`[]`))
		case http.MethodPost:
			posts.Add(1)
			body, _ := io.ReadAll(r.Body)
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			if payload["uniqueId"] != "new-imei" || payload["name"] != "OST-1" {
				t.Fatalf("payload %+v", payload)
			}
			_, _ = w.Write([]byte(`{"id":99,"uniqueId":"new-imei"}`))
		default:
			t.Fatalf("unexpected %s", r.Method)
		}
	}))
	defer srv.Close()

	c := traccar.NewHTTPDeviceClient(srv.URL, "tok")
	id, err := c.EnsureDevice(context.Background(), "new-imei", "OST-1")
	if err != nil {
		t.Fatal(err)
	}
	if id != "99" {
		t.Fatalf("id=%q", id)
	}
	if posts.Load() != 1 {
		t.Fatalf("posts=%d", posts.Load())
	}
}
