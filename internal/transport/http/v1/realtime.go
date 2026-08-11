package v1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/realtime"
	"github.com/ostoul/ostoul-api/internal/telemetry"
)

const (
	moroccoLatMin = 27.5
	moroccoLatMax = 36.0
	moroccoLngMin = -10.0
	moroccoLngMax = -1.0

	// reconcilePoll recovers from rare missed NOTIFY deliveries (ADR-0012).
	reconcilePoll = 45 * time.Second
	// legacyPoll is used when Realtime hub is unset (memory store / tests).
	legacyPoll = 2 * time.Second
)

func (h *Handler) streamPositions(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	last := map[string]string{}
	emitOne := func(p telemetry.Position) bool {
		fp := positionFingerprint(p)
		key := p.ID
		if key == "" {
			key = p.VehicleID
			if key == "" {
				key = p.DeviceID
			}
		}
		if prev, ok := last[key]; ok && prev == fp {
			return true
		}
		last[key] = fp
		b, err := json.Marshal(p)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: position\ndata: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	emitSnapshot := func() bool {
		if h.deps.Positions == nil {
			return true
		}
		items, err := h.deps.Positions.ListLatest(r.Context(), tid, 200)
		if err != nil {
			return false
		}
		h.enrichPositionAttribution(r, tid, items)
		for _, p := range items {
			if !emitOne(p) {
				return false
			}
		}
		return true
	}
	emitVehicle := func(vehicleID string) bool {
		if h.deps.Positions == nil || vehicleID == "" {
			return true
		}
		p, err := h.deps.Positions.LatestForVehicle(r.Context(), tid, vehicleID)
		if err != nil {
			return true
		}
		items := []telemetry.Position{p}
		h.enrichPositionAttribution(r, tid, items)
		return emitOne(items[0])
	}

	if !emitSnapshot() {
		return
	}

	var (
		sigCh  <-chan realtime.Signal
		cancel func()
		poll   *time.Ticker
	)
	if h.deps.Realtime != nil {
		sigCh, cancel = h.deps.Realtime.Subscribe(tid)
		defer cancel()
		poll = time.NewTicker(reconcilePoll)
	} else {
		poll = time.NewTicker(legacyPoll)
	}
	defer poll.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-poll.C:
			if !emitSnapshot() {
				return
			}
		case sig, ok := <-sigCh:
			if !ok {
				return
			}
			if sig.Kind != realtime.KindPosition {
				continue
			}
			if !emitVehicle(sig.EntityID) {
				return
			}
		}
	}
}

func positionFingerprint(p telemetry.Position) string {
	return fmt.Sprintf("%s|%s|%.6f|%.6f|%.2f|%.1f",
		p.ID, p.RecordedAt.UTC().Format(time.RFC3339Nano), p.Lat, p.Lng, p.SpeedKmh, p.Heading)
}

type mapCity struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

func (h *Handler) listMapCities(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []mapCity{}})
		return
	}
	sites, err := h.deps.Catalog.ListSites(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	type agg struct {
		latSum, lngSum float64
		n              int
	}
	byCity := map[string]*agg{}
	order := make([]string, 0)
	for _, s := range sites {
		name := s.City
		if name == "" {
			continue
		}
		lat, lng := siteXYToLatLng(s.X, s.Y)
		a, ok := byCity[name]
		if !ok {
			a = &agg{}
			byCity[name] = a
			order = append(order, name)
		}
		a.latSum += lat
		a.lngSum += lng
		a.n++
	}

	items := make([]mapCity, 0, len(order))
	for _, name := range order {
		a := byCity[name]
		items = append(items, mapCity{
			Name: name,
			Lat:  a.latSum / float64(a.n),
			Lng:  a.lngSum / float64(a.n),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func siteXYToLatLng(x, y float64) (lat, lng float64) {
	lng = moroccoLngMin + (x/100)*(moroccoLngMax-moroccoLngMin)
	lat = moroccoLatMax - (y/100)*(moroccoLatMax-moroccoLatMin)
	return lat, lng
}
