package maintenance

import (
	"strings"
	"time"
)

const (
	PMDueUrgencyOverdue = "overdue"
	PMDueUrgencyDueSoon = "due_soon"
)

const (
	PMDueKindWorkOrder   = "work_order"
	PMDueKindScheduleGap = "schedule_gap"
)

const DefaultPMDueDaysBeforeDays = 14

// DefaultPMDueDaysBefore returns the PM due-soon window when reminder settings are unset.
func DefaultPMDueDaysBefore() int {
	return DefaultPMDueDaysBeforeDays
}

// PMDueItem is one overdue/due-soon work order or unm materialized PM schedule gap.
type PMDueItem struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"`
	Urgency         string `json:"urgency"`
	VehicleID       string `json:"vehicleId,omitempty"`
	Vehicle         string `json:"vehicle"`
	TemplateID      string `json:"templateId,omitempty"`
	TemplateName    string `json:"templateName,omitempty"`
	WorkOrderID     string `json:"workOrderId,omitempty"`
	ScheduleID      string `json:"scheduleId,omitempty"`
	ServiceType     string `json:"serviceType"`
	Due             string `json:"due"`
	Detail          string `json:"detail,omitempty"`
	BlocksDispatch  bool   `json:"blocksDispatch,omitempty"`
	Priority        string `json:"priority,omitempty"`
	Assignee        string `json:"assignee,omitempty"`
	WorkOrderStatus string `json:"workOrderStatus,omitempty"`
}

// PMDueSummary aggregates PM due dashboard counts.
type PMDueSummary struct {
	Overdue     int `json:"overdue"`
	DueSoon     int `json:"dueSoon"`
	ScheduleGap int `json:"scheduleGap"`
	Total       int `json:"total"`
}

// PMDueResult is returned by GET /maintenance/pm-due.
type PMDueResult struct {
	DaysBefore int          `json:"daysBefore"`
	Summary    PMDueSummary `json:"summary"`
	Items      []PMDueItem  `json:"items"`
}

// WorkOrderOpen reports whether a work order status is still actionable for PM due.
func WorkOrderOpen(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "cancelled", "done", "closed":
		return false
	default:
		return true
	}
}

// ClassifyWorkOrderUrgency returns overdue, due_soon, or "" when not due yet.
func ClassifyWorkOrderUrgency(status, due string, daysBefore int, now time.Time) string {
	if !WorkOrderOpen(status) {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "overdue":
		return PMDueUrgencyOverdue
	case "due-soon", "due_soon":
		return PMDueUrgencyDueSoon
	}
	if daysBefore <= 0 {
		daysBefore = DefaultPMDueDaysBeforeDays
	}
	d, ok := parseDueDate(due)
	if !ok {
		return ""
	}
	today := dateOnlyUTC(now)
	dueDay := dateOnlyUTC(d)
	if dueDay.Before(today) {
		return PMDueUrgencyOverdue
	}
	windowEnd := today.AddDate(0, 0, daysBefore)
	if !dueDay.After(windowEnd) {
		return PMDueUrgencyDueSoon
	}
	return ""
}

func parseDueDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), true
		}
	}
	if len(raw) >= 10 {
		if t, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func dateOnlyUTC(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}
