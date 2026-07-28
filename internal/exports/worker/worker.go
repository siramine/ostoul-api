package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/ostoul/ostoul-api/internal/exports"
)

// ExportWorker claims queued export jobs and renders file content.
type ExportWorker struct {
	Store    exports.Store
	Renderer exports.Renderer
	Log      *slog.Logger
	Every    time.Duration
	Batch    int
}

func (w *ExportWorker) Run(ctx context.Context) {
	if w.Every <= 0 {
		w.Every = 2 * time.Second
	}
	if w.Batch <= 0 {
		w.Batch = 5
	}
	log := w.Log
	if log == nil {
		log = slog.Default()
	}
	ticker := time.NewTicker(w.Every)
	defer ticker.Stop()
	log.Info("export worker started")
	for {
		select {
		case <-ctx.Done():
			log.Info("export worker stopped")
			return
		case <-ticker.C:
			if err := w.tick(ctx); err != nil {
				log.Error("export tick", "err", err)
			}
		}
	}
}

func (w *ExportWorker) tick(ctx context.Context) error {
	jobs, err := w.Store.ClaimQueued(ctx, w.Batch)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		name, content, err := w.Renderer.Render(ctx, j.TenantID, j.Resource, j.Format, j.Filters)
		if err != nil {
			_ = w.Store.MarkFailed(ctx, j.ID, err.Error())
			continue
		}
		if err := w.Store.MarkReady(ctx, j.ID, name, content); err != nil {
			return err
		}
	}
	return nil
}
