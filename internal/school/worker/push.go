package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/ostoul/ostoul-api/internal/mobilepush"
	"github.com/ostoul/ostoul-api/internal/school"
)

// TokenLister loads push tokens for school subjects.
type TokenLister interface {
	ListPushTokensForSubjects(ctx context.Context, tenantID, subjectType string, subjectIDs []string, appID string) ([]school.PushToken, error)
	ListGuardiansPreferringArrival(ctx context.Context, tenantID, studentID string) ([]string, error)
	ListGuardiansPreferringMissed(ctx context.Context, tenantID, studentID string) ([]string, error)
	ListDriverUserIDs(ctx context.Context, tenantID, driverID string) ([]string, error)
	ListRunStudentGuardianIDs(ctx context.Context, tenantID, runID string) ([]string, error)
}

// PushSender delivers push notifications (no-op OK when FCM/APNs unset).
type PushSender interface {
	Send(ctx context.Context, tokens []mobilepush.DeviceToken, title, body string, data map[string]string) error
}

// NoopPushSender logs push intents without delivering.
type NoopPushSender struct {
	Log *slog.Logger
}

func (n *NoopPushSender) Send(ctx context.Context, tokens []mobilepush.DeviceToken, title, body string, data map[string]string) error {
	return (&mobilepush.NoopSender{Log: n.Log}).Send(ctx, tokens, title, body, data)
}

// SchoolPushHook fans out S4 events to registered mobile tokens.
type SchoolPushHook struct {
	Tokens TokenLister
	Sender PushSender
	Log    *slog.Logger
}

func (h *SchoolPushHook) sender() PushSender {
	if h.Sender != nil {
		return h.Sender
	}
	return &NoopPushSender{Log: h.Log}
}

func toDeviceTokens(in []school.PushToken) []mobilepush.DeviceToken {
	out := make([]mobilepush.DeviceToken, 0, len(in))
	for _, t := range in {
		out = append(out, mobilepush.DeviceToken{Platform: t.Platform, Token: t.Token, AppID: t.AppID})
	}
	return out
}

func (h *SchoolPushHook) NotifyMissedPickup(ctx context.Context, tenantID, runID, studentID, stopID, vehicleID, driverID string) error {
	if h == nil || h.Tokens == nil {
		return nil
	}
	title := "Missed pickup"
	body := fmt.Sprintf("Student was not boarded at stop %s", stopID)
	data := map[string]string{
		"type": "school.missed_pickup", "runId": runID, "studentId": studentID, "stopId": stopID,
	}
	if gids, err := h.Tokens.ListGuardiansPreferringMissed(ctx, tenantID, studentID); err == nil && len(gids) > 0 {
		toks, _ := h.Tokens.ListPushTokensForSubjects(ctx, tenantID, school.PushSubjectGuardian, gids, school.PushAppSchoolParent)
		_ = h.sender().Send(ctx, toDeviceTokens(toks), title, body, data)
	}
	if driverID != "" {
		if uids, err := h.Tokens.ListDriverUserIDs(ctx, tenantID, driverID); err == nil && len(uids) > 0 {
			toks, _ := h.Tokens.ListPushTokensForSubjects(ctx, tenantID, school.PushSubjectDriver, uids, school.PushAppOstoulDriver)
			_ = h.sender().Send(ctx, toDeviceTokens(toks), title, body, data)
		}
	}
	return nil
}

func (h *SchoolPushHook) NotifyArrivalImminent(ctx context.Context, tenantID, runID, studentID string, etaAt time.Time, distanceM float64) error {
	if h == nil || h.Tokens == nil {
		return nil
	}
	gids, err := h.Tokens.ListGuardiansPreferringArrival(ctx, tenantID, studentID)
	if err != nil || len(gids) == 0 {
		return err
	}
	toks, _ := h.Tokens.ListPushTokensForSubjects(ctx, tenantID, school.PushSubjectGuardian, gids, school.PushAppSchoolParent)
	title := "Bus arriving soon"
	body := fmt.Sprintf("About %.0f m away · ETA %s", distanceM, etaAt.UTC().Format(time.RFC3339))
	return h.sender().Send(ctx, toDeviceTokens(toks), title, body, map[string]string{
		"type": "school.arrival_imminent", "runId": runID, "studentId": studentID,
		"etaAt": etaAt.UTC().Format(time.RFC3339),
	})
}

func (h *SchoolPushHook) NotifyRouteDeviated(ctx context.Context, tenantID, runID, vehicleID, driverID string, notifyParent bool) error {
	if h == nil || h.Tokens == nil {
		return nil
	}
	title := "Route deviation"
	body := fmt.Sprintf("Run %s left the planned corridor", runID)
	data := map[string]string{"type": "school.route_deviated", "runId": runID, "vehicleId": vehicleID}
	if driverID != "" {
		if uids, err := h.Tokens.ListDriverUserIDs(ctx, tenantID, driverID); err == nil && len(uids) > 0 {
			toks, _ := h.Tokens.ListPushTokensForSubjects(ctx, tenantID, school.PushSubjectDriver, uids, school.PushAppOstoulDriver)
			_ = h.sender().Send(ctx, toDeviceTokens(toks), title, body, data)
		}
	}
	if notifyParent {
		if gids, err := h.Tokens.ListRunStudentGuardianIDs(ctx, tenantID, runID); err == nil && len(gids) > 0 {
			toks, _ := h.Tokens.ListPushTokensForSubjects(ctx, tenantID, school.PushSubjectGuardian, gids, school.PushAppSchoolParent)
			_ = h.sender().Send(ctx, toDeviceTokens(toks), title, body, data)
		}
	}
	return nil
}
