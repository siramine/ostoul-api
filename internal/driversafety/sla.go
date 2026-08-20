package driversafety

import (
	"strings"
	"time"
)

// Platform coaching SLA clocks (COMP-07). Computed on read — no DB columns.
const (
	AcknowledgeSLAHours = 24
	CompleteSLAHours    = 168 // 7 days
	AcknowledgeDueSoon  = 6 * time.Hour
	CompleteDueSoon     = 24 * time.Hour
)

// Coaching SLA states (aligned with field-service vocabulary).
const (
	SLAStateOK       = "ok"
	SLAStateDueSoon  = "due_soon"
	SLAStateBreached = "breached"
	SLAStateNone     = "none"
)

// Coaching SLA phases.
const (
	SLAPhaseAcknowledge = "acknowledge"
	SLAPhaseComplete    = "complete"
	SLAPhaseClosed      = "closed"
)

// CoachingSLA is the live SLA clock for one coaching item.
type CoachingSLA struct {
	AcknowledgeDueAt string `json:"acknowledgeDueAt"`
	CompleteDueAt    string `json:"completeDueAt"`
	State            string `json:"state"` // ok|due_soon|breached|none
	Phase            string `json:"phase"` // acknowledge|complete|closed
}

// AttachSLA fills item.SLA from createdAt + status using platform clocks.
func AttachSLA(item *CoachingItem, now time.Time) {
	if item == nil {
		return
	}
	item.SLA = ComputeCoachingSLA(item.Status, item.CreatedAt, now)
}

// ComputeCoachingSLA derives acknowledge/complete due times and live state.
func ComputeCoachingSLA(status, createdAtRFC3339 string, now time.Time) CoachingSLA {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	now = now.UTC()
	created, err := time.Parse(time.RFC3339, strings.TrimSpace(createdAtRFC3339))
	if err != nil {
		return CoachingSLA{State: SLAStateNone, Phase: SLAPhaseClosed}
	}
	created = created.UTC()
	ackDue := created.Add(time.Duration(AcknowledgeSLAHours) * time.Hour)
	completeDue := created.Add(time.Duration(CompleteSLAHours) * time.Hour)
	out := CoachingSLA{
		AcknowledgeDueAt: ackDue.Format(time.RFC3339),
		CompleteDueAt:    completeDue.Format(time.RFC3339),
	}
	st := strings.TrimSpace(status)
	switch st {
	case StatusDone, StatusDismissed:
		out.State = SLAStateNone
		out.Phase = SLAPhaseClosed
		return out
	case StatusAcknowledged:
		out.Phase = SLAPhaseComplete
		out.State = liveSLAState(now, completeDue, CompleteDueSoon)
		return out
	default: // open (and unknown → treat as open)
		out.Phase = SLAPhaseAcknowledge
		out.State = liveSLAState(now, ackDue, AcknowledgeDueSoon)
		return out
	}
}

func liveSLAState(now, due time.Time, dueSoonWindow time.Duration) string {
	if now.After(due) {
		return SLAStateBreached
	}
	if due.Sub(now) <= dueSoonWindow {
		return SLAStateDueSoon
	}
	return SLAStateOK
}

// ValidSLAFilter reports whether a coaching list sla= query value is allowed.
func ValidSLAFilter(s string) bool {
	switch strings.TrimSpace(s) {
	case "", SLAStateOK, SLAStateDueSoon, SLAStateBreached:
		return true
	default:
		return false
	}
}
