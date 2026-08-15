package worker

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/fieldservice"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerFieldServiceSLA = "fieldservice-sla"

// SLAStore is the field-service surface used by SLAWorker.
type SLAStore interface {
	ListDueSLABreaches(ctx context.Context, limit int) ([]fieldservice.DueSLABreach, error)
	ListDueSLARescues(ctx context.Context, limit int) ([]fieldservice.DueSLARescue, error)
	RecordSLAEvent(ctx context.Context, tenantID string, in fieldservice.RecordSLAEventInput) (fieldservice.SLAEvent, bool, error)
	SetSLAEventAlertID(ctx context.Context, tenantID, eventID, alertID string) error
	LookupOpenJobForRescue(ctx context.Context, tenantID, jobID string) (fieldservice.DueSLARescue, bool, error)
}

// AlertCreator creates alert rows for SLA breaches.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

// SLAWorker polls open jobs past sla_due_at (breach once) and completes rescues.
type SLAWorker struct {
	Pool   *pgxpool.Pool
	FS     SLAStore
	Alerts AlertCreator
	Bus    eventbus.Bus
	Log    *slog.Logger
	// ClaimIdempotency overrides outbox.ClaimIdempotency when set (tests).
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
}

func (w *SLAWorker) claim(ctx context.Context, consumer, key string) (bool, error) {
	if w.ClaimIdempotency != nil {
		return w.ClaimIdempotency(ctx, consumer, key)
	}
	if w.Pool == nil {
		return true, nil
	}
	return outbox.ClaimIdempotency(ctx, w.Pool, consumer, key)
}

func (w *SLAWorker) Run(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 60 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := w.tick(ctx); err != nil && w.Log != nil {
				w.Log.Warn("fieldservice-sla tick", "err", err)
			}
		}
	}
}

func (w *SLAWorker) tick(ctx context.Context) error {
	if w.FS == nil {
		return nil
	}
	breaches, err := w.FS.ListDueSLABreaches(ctx, 200)
	if err != nil {
		return err
	}
	for _, b := range breaches {
		if err := w.processBreach(ctx, b); err != nil && w.Log != nil {
			w.Log.Warn("fieldservice-sla breach", "jobId", b.JobID, "err", err)
		}
	}
	rescues, err := w.FS.ListDueSLARescues(ctx, 200)
	if err != nil {
		return err
	}
	for _, r := range rescues {
		if err := w.processRescue(ctx, r); err != nil && w.Log != nil {
			w.Log.Warn("fieldservice-sla rescue", "jobId", r.JobID, "err", err)
		}
	}
	return nil
}

// TickForTest runs one SLA poll cycle (unit tests).
func (w *SLAWorker) TickForTest(ctx context.Context) error {
	return w.tick(ctx)
}

// Handle consumes job.status_changed to rescue promptly when a breached job completes.
func (w *SLAWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypeJobStatusChanged || w.FS == nil {
		return nil
	}
	status, _ := evt.Payload["to"].(string)
	if status == "" {
		status, _ = evt.Payload["status"].(string)
	}
	if strings.ToLower(strings.TrimSpace(status)) != "completed" {
		return nil
	}
	jobID, _ := evt.Payload["jobId"].(string)
	if jobID == "" {
		return nil
	}
	ok, err := w.claim(ctx, ConsumerFieldServiceSLA, evt.IdempotencyKey+":fs-rescue")
	if err != nil || !ok {
		return err
	}
	r, found, err := w.FS.LookupOpenJobForRescue(ctx, evt.TenantID, jobID)
	if err != nil || !found {
		return err
	}
	return w.processRescue(ctx, r)
}

func (w *SLAWorker) processBreach(ctx context.Context, b fieldservice.DueSLABreach) error {
	dueUnix := b.SLADueAt.UTC().Unix()
	dedupe := fmt.Sprintf("fs.sla.breach:%s:%d", b.JobID, dueUnix)
	ok, err := w.claim(ctx, ConsumerFieldServiceSLA, dedupe)
	if err != nil || !ok {
		return err
	}
	due := b.SLADueAt.UTC()
	ev, created, err := w.FS.RecordSLAEvent(ctx, b.TenantID, fieldservice.RecordSLAEventInput{
		JobID: b.JobID, Kind: fieldservice.SLAEventBreached, SLADueAt: &due,
		DedupeKey: dedupe, OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	payload := map[string]any{
		"jobId": b.JobID, "reference": b.Reference, "slaDueAt": due.Format(time.RFC3339),
		"status": b.Status, "eventId": ev.ID,
	}
	if b.VehicleID != "" {
		payload["vehicleId"] = b.VehicleID
	}
	if w.Alerts != nil {
		al, err := w.Alerts.Create(ctx, alerts.Alert{
			TenantID:  b.TenantID,
			Severity:  alerts.SeverityWarning,
			Type:      "fieldservice_sla_breached",
			VehicleID: b.VehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		_ = w.FS.SetSLAEventAlertID(ctx, b.TenantID, ev.ID, al.ID)
		payload["alertId"] = al.ID
		_ = w.publish(ctx, eventbus.TypeAlertCreated, b.TenantID, al.ID+":fs-sla-breach", map[string]any{
			"alertId": al.ID, "type": "fieldservice_sla_breached",
			"vehicleId": b.VehicleID, "jobId": b.JobID,
		})
	}
	return w.publish(ctx, eventbus.TypeFieldServiceSLABreached, b.TenantID, dedupe, payload)
}

func (w *SLAWorker) processRescue(ctx context.Context, r fieldservice.DueSLARescue) error {
	dueUnix := int64(0)
	if r.SLADueAt != nil {
		dueUnix = r.SLADueAt.UTC().Unix()
	}
	dedupe := fmt.Sprintf("fs.sla.rescue:%s:%d", r.JobID, dueUnix)
	ok, err := w.claim(ctx, ConsumerFieldServiceSLA, dedupe)
	if err != nil || !ok {
		return err
	}
	ev, created, err := w.FS.RecordSLAEvent(ctx, r.TenantID, fieldservice.RecordSLAEventInput{
		JobID: r.JobID, Kind: fieldservice.SLAEventRescued, SLADueAt: r.SLADueAt,
		DedupeKey: dedupe, OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	payload := map[string]any{
		"jobId": r.JobID, "reference": r.Reference, "eventId": ev.ID,
		"completedAt": r.CompletedAt.UTC().Format(time.RFC3339),
	}
	if r.SLADueAt != nil {
		payload["slaDueAt"] = r.SLADueAt.UTC().Format(time.RFC3339)
	}
	if r.VehicleID != "" {
		payload["vehicleId"] = r.VehicleID
	}
	return w.publish(ctx, eventbus.TypeFieldServiceSLARescued, r.TenantID, dedupe, payload)
}

func (w *SLAWorker) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) error {
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: ConsumerFieldServiceSLA, Payload: payload,
	})
}
