package eventbus

import (
	"fmt"
	"time"
)

// PartitionKey returns the Kafka message key for per-entity ordering.
// Preference: vehicleId → deviceId → tenantId → event id.
func PartitionKey(evt Envelope) string {
	if evt.Payload != nil {
		if v, ok := evt.Payload["vehicleId"].(string); ok && v != "" {
			return v
		}
		if v, ok := evt.Payload["deviceId"].(string); ok && v != "" {
			return v
		}
	}
	if evt.TenantID != "" {
		return evt.TenantID
	}
	if evt.ID != "" {
		return evt.ID
	}
	return "unknown"
}

// IsStale reports whether candidate occurred before (or equal to) the last applied event.
// Equal timestamps are treated as stale to keep idempotent current-state updates stable.
func IsStale(lastApplied, candidate time.Time) bool {
	if candidate.IsZero() {
		return false
	}
	if lastApplied.IsZero() {
		return false
	}
	return !candidate.After(lastApplied)
}

// WithinLateSkew reports whether an event is late but still acceptable for history
// persistence (default skew budget is 15 minutes).
func WithinLateSkew(occurredAt, now time.Time, skew time.Duration) bool {
	if skew <= 0 {
		skew = 15 * time.Minute
	}
	if occurredAt.IsZero() || now.IsZero() {
		return true
	}
	return !occurredAt.Before(now.Add(-skew))
}

// Delay returns exponential backoff for a 1-based attempt index after a failure.
func (p RetryPolicy) Delay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	base := p.Backoff
	if base <= 0 {
		base = time.Second
	}
	max := p.MaxBackoff
	if max <= 0 {
		max = 30 * time.Second
	}
	shift := attempt - 1
	if shift > 5 {
		shift = 5
	}
	d := base * time.Duration(1<<uint(shift))
	if d > max {
		d = max
	}
	return d
}

// EffectiveMaxAttempts returns MaxAttempts or DefaultRetry's value.
func (p RetryPolicy) EffectiveMaxAttempts() int {
	if p.MaxAttempts <= 0 {
		return DefaultRetry().MaxAttempts
	}
	return p.MaxAttempts
}

// String describes the policy for logs.
func (p RetryPolicy) String() string {
	return fmt.Sprintf("max=%d backoff=%s maxBackoff=%s", p.EffectiveMaxAttempts(), p.Backoff, p.MaxBackoff)
}
