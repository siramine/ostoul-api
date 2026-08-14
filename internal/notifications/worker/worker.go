package worker

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/notifications"
	"github.com/ostoul/ostoul-api/internal/outbox"
)

const ConsumerNotifications = "notifications"

// NotificationWorker fans out in-app notices from domain events.
type NotificationWorker struct {
	Pool  *pgxpool.Pool
	Notif notifications.Service
}

func (w *NotificationWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeOverspeed, eventbus.TypeAlertCreated,
		eventbus.TypeGeofenceEntered, eventbus.TypeGeofenceExited, eventbus.TypeTripStarted,
		eventbus.TypeJobCreated, eventbus.TypeJobAssigned, eventbus.TypeJobLate, eventbus.TypeJobStatusChanged,
		eventbus.TypeStopArrived, eventbus.TypeStopArriveSuggested, eventbus.TypeStopCompleted,
		eventbus.TypePODSubmitted, eventbus.TypeDVIRSubmitted, eventbus.TypeDVIRFailed,
		eventbus.TypeRouteDeviated,
		eventbus.TypeSchoolMissedPickup, eventbus.TypeSchoolArrivalImminent, eventbus.TypeSchoolRouteDeviated,
		eventbus.TypeSchoolSOS, eventbus.TypeSchoolStudentBoarded, eventbus.TypeSchoolStudentAlighted:
	default:
		return nil
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerNotifications, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	if w.Notif == nil {
		return nil
	}
	title, body, sourceID := describe(evt)
	return w.Notif.FanOut(ctx, evt.TenantID, title, body, string(evt.Type), sourceID)
}

func describe(evt eventbus.Envelope) (title, body, sourceID string) {
	sourceID, _ = evt.Payload["alertId"].(string)
	if sourceID == "" {
		sourceID, _ = evt.Payload["tripId"].(string)
	}
	if sourceID == "" {
		sourceID = evt.IdempotencyKey
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	jobID, _ := evt.Payload["jobId"].(string)
	stopID, _ := evt.Payload["stopId"].(string)
	switch evt.Type {
	case eventbus.TypeOverspeed:
		speed, _ := evt.Payload["speedKmh"].(float64)
		limit, _ := evt.Payload["limitKmh"].(float64)
		title = "Overspeed alert"
		body = fmt.Sprintf("Vehicle %s at %.0f km/h (limit %.0f)", vehicleID, speed, limit)
	case eventbus.TypeAlertCreated:
		title = "Alert"
		if t, _ := evt.Payload["type"].(string); t != "" {
			title = "Alert: " + t
		}
		body = fmt.Sprintf("Vehicle %s — %s", vehicleID, sourceID)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
			body = fmt.Sprintf("New alert for vehicle %s", vehicleID)
		}
	case eventbus.TypeGeofenceEntered:
		gf, _ := evt.Payload["geofenceId"].(string)
		title = "Geofence entered"
		body = fmt.Sprintf("Vehicle %s entered geofence %s", vehicleID, gf)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
		}
	case eventbus.TypeGeofenceExited:
		gf, _ := evt.Payload["geofenceId"].(string)
		title = "Geofence exited"
		body = fmt.Sprintf("Vehicle %s exited geofence %s", vehicleID, gf)
	case eventbus.TypeTripStarted:
		tripID, _ := evt.Payload["tripId"].(string)
		title = "Trip started"
		body = fmt.Sprintf("Vehicle %s started trip %s", vehicleID, tripID)
		sourceID = tripID
	case eventbus.TypeJobCreated:
		title = "Job created"
		body = fmt.Sprintf("Job %s created", jobID)
		sourceID = jobID
	case eventbus.TypeJobAssigned:
		title = "Job assigned"
		body = fmt.Sprintf("Job %s assigned to vehicle %s", jobID, vehicleID)
		sourceID = jobID
	case eventbus.TypeJobLate:
		title = "Job stop late"
		body = fmt.Sprintf("Job %s stop %s is past window", jobID, stopID)
		sourceID = jobID
	case eventbus.TypeRouteDeviated:
		title = "Route deviation"
		body = fmt.Sprintf("Vehicle %s left planned corridor on job %s", vehicleID, jobID)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
		} else {
			sourceID = jobID
		}
	case eventbus.TypeJobStatusChanged:
		to, _ := evt.Payload["to"].(string)
		title = "Job status"
		body = fmt.Sprintf("Job %s → %s", jobID, to)
		sourceID = jobID
	case eventbus.TypeStopArrived:
		title = "Stop arrived"
		body = fmt.Sprintf("Job %s arrived at stop %s", jobID, stopID)
		sourceID = stopID
	case eventbus.TypeStopArriveSuggested:
		title = "Arrive suggested"
		body = fmt.Sprintf("Job %s may have arrived at stop %s", jobID, stopID)
		sourceID = stopID
	case eventbus.TypeStopCompleted:
		title = "Stop completed"
		body = fmt.Sprintf("Job %s completed stop %s", jobID, stopID)
		sourceID = stopID
	case eventbus.TypePODSubmitted:
		podID, _ := evt.Payload["podId"].(string)
		title = "POD submitted"
		body = fmt.Sprintf("Proof of delivery for job %s", jobID)
		sourceID = podID
	case eventbus.TypeDVIRSubmitted:
		subID, _ := evt.Payload["submissionId"].(string)
		title = "DVIR submitted"
		body = fmt.Sprintf("Vehicle %s DVIR recorded", vehicleID)
		sourceID = subID
	case eventbus.TypeDVIRFailed:
		subID, _ := evt.Payload["submissionId"].(string)
		title = "DVIR out of service"
		body = fmt.Sprintf("Vehicle %s failed DVIR", vehicleID)
		sourceID = subID
	case eventbus.TypeSchoolMissedPickup:
		studentID, _ := evt.Payload["studentId"].(string)
		stopID, _ := evt.Payload["stopId"].(string)
		title = "School missed pickup"
		body = fmt.Sprintf("Student %s missed at stop %s", studentID, stopID)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
		}
	case eventbus.TypeSchoolArrivalImminent:
		studentID, _ := evt.Payload["studentId"].(string)
		title = "School arrival imminent"
		body = fmt.Sprintf("Bus nearing student %s", studentID)
		sourceID, _ = evt.Payload["runId"].(string)
	case eventbus.TypeSchoolRouteDeviated:
		runID, _ := evt.Payload["runId"].(string)
		title = "School route deviation"
		body = fmt.Sprintf("Vehicle %s left corridor on run %s", vehicleID, runID)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
		}
	case eventbus.TypeSchoolSOS:
		runID, _ := evt.Payload["runId"].(string)
		title = "School SOS"
		body = fmt.Sprintf("Driver SOS on run %s (vehicle %s)", runID, vehicleID)
		if aid, _ := evt.Payload["alertId"].(string); aid != "" {
			sourceID = aid
		}
	case eventbus.TypeSchoolStudentBoarded:
		studentID, _ := evt.Payload["studentId"].(string)
		title = "Student boarded"
		body = fmt.Sprintf("Student %s boarded", studentID)
		sourceID, _ = evt.Payload["attendanceId"].(string)
	case eventbus.TypeSchoolStudentAlighted:
		studentID, _ := evt.Payload["studentId"].(string)
		title = "Student alighted"
		body = fmt.Sprintf("Student %s alighted", studentID)
		sourceID, _ = evt.Payload["attendanceId"].(string)
	default:
		title = string(evt.Type)
		body = vehicleID
	}
	return title, body, sourceID
}
