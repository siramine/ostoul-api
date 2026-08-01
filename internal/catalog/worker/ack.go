package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/ostoul/ostoul-api/internal/catalog"
)

// AckWorker fails stale OTA device rows that never received commandResult / firmware hint.
type AckWorker struct {
	Catalog catalog.Service
	Timeout time.Duration
	Every   time.Duration
	Log     *slog.Logger
}

func (w *AckWorker) Run(ctx context.Context) {
	if w.Catalog == nil {
		return
	}
	if w.Every <= 0 {
		w.Every = 60 * time.Second
	}
	if w.Timeout <= 0 {
		w.Timeout = 24 * time.Hour
	}
	log := w.Log
	if log == nil {
		log = slog.Default()
	}
	ticker := time.NewTicker(w.Every)
	defer ticker.Stop()
	log.Info("ota ack worker started", "timeout", w.Timeout.String())
	for {
		select {
		case <-ctx.Done():
			log.Info("ota ack worker stopped")
			return
		case <-ticker.C:
			n, err := w.Catalog.FailStaleOtaDevices(ctx, w.Timeout)
			if err != nil {
				log.Error("ota ack tick", "err", err)
				continue
			}
			if n > 0 {
				log.Info("ota ack timeout", "devices", n)
			}
		}
	}
}
