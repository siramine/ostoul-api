package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/ostoul/ostoul-api/internal/gdpr"
)

// Worker claims queued GDPR requests and drives them to a terminal status.
type Worker struct {
	Store     gdpr.Store
	Processor gdpr.Processor
	Log       *slog.Logger
	Every     time.Duration
	Batch     int
}

func (w *Worker) Run(ctx context.Context) {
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
	log.Info("gdpr worker started")
	for {
		select {
		case <-ctx.Done():
			log.Info("gdpr worker stopped")
			return
		case <-ticker.C:
			if err := w.tick(ctx); err != nil {
				log.Error("gdpr tick", "err", err)
			}
		}
	}
}

func (w *Worker) tick(ctx context.Context) error {
	jobs, err := w.Store.ClaimQueued(ctx, w.Batch)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		summary, err := w.Processor.Process(ctx, j)
		if err != nil {
			_ = w.Store.MarkHeld(ctx, j.ID, err.Error())
			continue
		}
		if err := w.Store.MarkCompleted(ctx, j.ID, summary); err != nil {
			return err
		}
	}
	return nil
}
