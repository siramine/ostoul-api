package traccar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// ListPositions fetches current positions from Traccar GET /api/positions (gap-fill backfill).
func (c *HTTPClient) ListPositions(ctx context.Context) ([]RawPosition, error) {
	if c.Token == "" {
		return nil, fmt.Errorf("traccar api token not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/positions", nil)
	if err != nil {
		return nil, err
	}
	c.authorize(req)
	res, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("traccar list positions status %d: %s", res.StatusCode, string(raw))
	}
	var positions []RawPosition
	if err := json.Unmarshal(raw, &positions); err != nil {
		return nil, err
	}
	return positions, nil
}

// BackfillWorker polls Traccar positions and feeds the Bridge for gap fill.
// Idempotent via traccar:{deviceId}:{positionId}. Skips unmapped devices.
type BackfillWorker struct {
	Client   *HTTPClient
	Bridge   *Bridge
	Interval time.Duration
	Log      *slog.Logger
}

// Run ticks until ctx is cancelled. No-op when Interval <= 0 or Client/Bridge unset.
func (w *BackfillWorker) Run(ctx context.Context) {
	if w == nil || w.Interval <= 0 || w.Client == nil || w.Bridge == nil {
		return
	}
	log := w.Log
	if log == nil {
		log = slog.Default()
	}
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()
	log.Info("traccar position backfill started", "interval", w.Interval)
	w.tick(ctx, log)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.tick(ctx, log)
		}
	}
}

func (w *BackfillWorker) tick(ctx context.Context, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	positions, err := w.Client.ListPositions(ctx)
	if err != nil {
		log.Warn("traccar backfill list", "err", err)
		return
	}
	var okN, skipN, errN int
	for i := range positions {
		EnrichRaw(&positions[i])
		if err := w.Bridge.OnPosition(ctx, positions[i]); err != nil {
			if isNotFoundErr(err) {
				skipN++
				continue
			}
			errN++
			log.Debug("traccar backfill position", "deviceId", positions[i].DeviceID, "err", err)
			continue
		}
		okN++
	}
	if okN > 0 || errN > 0 {
		log.Info("traccar backfill tick", "applied", okN, "unmapped", skipN, "errors", errN)
	}
}

func isNotFoundErr(err error) bool {
	ae, ok := err.(*apperr.Error)
	return ok && ae.Code == apperr.CodeNotFound
}
