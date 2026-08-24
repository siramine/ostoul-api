package platformcontrol

import (
	"fmt"
	"time"
)

// HealthInputs are assembled by handlers from billing, reliability, DLQ, and telemetry.
type HealthInputs struct {
	SubscriptionStatus string
	TrialEndsAt        *time.Time
	Online             int
	Stale              int
	Offline            int
	DeviceCount        int
	LastMessageAt      *time.Time
	PendingDLQ         int
	QuotaVehicles      float64
	QuotaDevices       float64
	QuotaSeats         float64
	Now                time.Time
}

// EvaluateTenantHealth applies the Phase 2 signal table; worst signal wins.
func EvaluateTenantHealth(in HealthInputs) TenantHealth {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	signals := []HealthSignal{
		subscriptionSignal(in.SubscriptionStatus, in.TrialEndsAt, now),
		connectivitySignal(in.Online, in.Stale, in.Offline, in.DeviceCount),
		telemetrySignal(in.LastMessageAt, in.DeviceCount, now),
		dlqSignal(in.PendingDLQ),
		quotaSignal(in.QuotaVehicles, in.QuotaDevices, in.QuotaSeats),
	}
	status := HealthHealthy
	known := false
	for _, s := range signals {
		switch s.Level {
		case SignalCritical:
			status = HealthCritical
			known = true
		case SignalDegraded:
			if status != HealthCritical {
				status = HealthDegraded
			}
			known = true
		case SignalOK:
			known = true
		case SignalUnknown:
			// insufficient data for this signal only
		}
	}
	if !known {
		status = HealthUnknown
	}
	return TenantHealth{
		Status:             status,
		AsOf:               now,
		Signals:            signals,
		RecommendedActions: recommendedActions(signals),
	}
}

func subscriptionSignal(status string, trialEnds *time.Time, now time.Time) HealthSignal {
	switch status {
	case "suspended", "expired", "canceled":
		return HealthSignal{Code: "subscription", Level: SignalCritical, Detail: "status " + status}
	case "past_due":
		return HealthSignal{Code: "subscription", Level: SignalDegraded, Detail: "status past_due"}
	case "trialing":
		if trialEnds != nil {
			left := trialEnds.Sub(now)
			if left < 3*24*time.Hour {
				return HealthSignal{
					Code:   "subscription",
					Level:  SignalDegraded,
					Detail: fmt.Sprintf("trial ending in %.0fh", left.Hours()),
				}
			}
		}
		return HealthSignal{Code: "subscription", Level: SignalOK, Detail: "status trialing"}
	case "active", "":
		if status == "" {
			return HealthSignal{Code: "subscription", Level: SignalUnknown, Detail: "status unknown"}
		}
		return HealthSignal{Code: "subscription", Level: SignalOK, Detail: "status active"}
	default:
		return HealthSignal{Code: "subscription", Level: SignalOK, Detail: "status " + status}
	}
}

func connectivitySignal(online, stale, offline, deviceCount int) HealthSignal {
	total := online + stale + offline
	if total == 0 && deviceCount == 0 {
		return HealthSignal{Code: "connectivity", Level: SignalUnknown, Detail: "no vehicles or devices"}
	}
	if total == 0 {
		// fall back to device inventory when reliability has no vehicles
		total = deviceCount
	}
	bad := stale + offline
	if total == 0 {
		return HealthSignal{Code: "connectivity", Level: SignalUnknown, Detail: "no presence data"}
	}
	pct := float64(bad) / float64(total)
	detail := fmt.Sprintf("%d/%d devices offline or stale", bad, total)
	if online == 0 && deviceCount > 5 {
		return HealthSignal{Code: "connectivity", Level: SignalCritical, Detail: detail}
	}
	if pct > 0.60 {
		return HealthSignal{Code: "connectivity", Level: SignalCritical, Detail: detail}
	}
	if pct > 0.30 {
		return HealthSignal{Code: "connectivity", Level: SignalDegraded, Detail: detail}
	}
	return HealthSignal{Code: "connectivity", Level: SignalOK, Detail: detail}
}

func telemetrySignal(last *time.Time, deviceCount int, now time.Time) HealthSignal {
	if deviceCount == 0 {
		return HealthSignal{Code: "telemetry", Level: SignalUnknown, Detail: "no devices"}
	}
	if last == nil || last.IsZero() {
		return HealthSignal{Code: "telemetry", Level: SignalCritical, Detail: "no messages received"}
	}
	age := now.Sub(last.UTC())
	detail := fmt.Sprintf("last message %s ago", formatAge(age))
	if age > 72*time.Hour {
		return HealthSignal{Code: "telemetry", Level: SignalCritical, Detail: detail}
	}
	if age > 24*time.Hour {
		return HealthSignal{Code: "telemetry", Level: SignalDegraded, Detail: detail}
	}
	return HealthSignal{Code: "telemetry", Level: SignalOK, Detail: detail}
}

func dlqSignal(pending int) HealthSignal {
	detail := fmt.Sprintf("%d pending", pending)
	if pending >= 20 {
		return HealthSignal{Code: "dlq", Level: SignalCritical, Detail: detail}
	}
	if pending >= 5 {
		return HealthSignal{Code: "dlq", Level: SignalDegraded, Detail: detail}
	}
	return HealthSignal{Code: "dlq", Level: SignalOK, Detail: detail}
}

func quotaSignal(vehicles, devices, seats float64) HealthSignal {
	worst := 0.0
	label := "ok"
	check := func(name string, v float64) {
		if v > worst {
			worst = v
			label = fmt.Sprintf("%s %.0f%%", name, v*100)
		}
	}
	check("vehicles", vehicles)
	check("devices", devices)
	check("seats", seats)
	detail := label
	if worst >= 0.95 {
		return HealthSignal{Code: "quota", Level: SignalCritical, Detail: detail}
	}
	if worst >= 0.80 {
		return HealthSignal{Code: "quota", Level: SignalDegraded, Detail: detail}
	}
	if worst <= 0 {
		return HealthSignal{Code: "quota", Level: SignalOK, Detail: "within limits"}
	}
	return HealthSignal{Code: "quota", Level: SignalOK, Detail: detail}
}

func recommendedActions(signals []HealthSignal) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, sig := range signals {
		if sig.Level != SignalDegraded && sig.Level != SignalCritical {
			continue
		}
		switch sig.Code {
		case "subscription":
			add("Confirm billing status with customer")
		case "connectivity":
			add("Review device power on stale fleet")
		case "telemetry":
			add("Check ingest / device connectivity")
		case "dlq":
			add("Inspect pending DLQ entries for this tenant")
		case "quota":
			add("Consider plan upgrade if usage is sustained")
		}
	}
	return out
}

func formatAge(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%.0fm", d.Minutes())
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("%.0fh", d.Hours())
	}
	return fmt.Sprintf("%.0fd", d.Hours()/24)
}
