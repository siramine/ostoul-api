package construction

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// InSchedule reports whether at falls inside the worksite's allowed work window
// in the worksite timezone. Empty start/end defaults to always in schedule.
// Same-day windows use start <= t < end; overnight windows (start >= end) wrap midnight.
func InSchedule(scheduleStart, scheduleEnd, timezone string, at time.Time) bool {
	start := strings.TrimSpace(scheduleStart)
	end := strings.TrimSpace(scheduleEnd)
	if start == "" && end == "" {
		return true
	}
	if start == "" {
		start = "00:00"
	}
	if end == "" {
		end = "23:59"
	}
	loc := time.UTC
	if tz := strings.TrimSpace(timezone); tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
	}
	local := at.In(loc)
	mins := local.Hour()*60 + local.Minute()
	sm, errS := parseHHMM(start)
	em, errE := parseHHMM(end)
	if errS != nil || errE != nil {
		return true
	}
	if sm == em {
		return true // full-day window
	}
	if sm < em {
		return mins >= sm && mins < em
	}
	// Overnight: e.g. 22:00–06:00
	return mins >= sm || mins < em
}

func parseHHMM(s string) (int, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid HH:MM")
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil || h < 0 || h > 23 {
		return 0, fmt.Errorf("invalid hour")
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m > 59 {
		return 0, fmt.Errorf("invalid minute")
	}
	return h*60 + m, nil
}

// NormalizeScheduleHHMM validates and normalizes HH:MM (optional leading zero).
func NormalizeScheduleHHMM(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	mins, err := parseHHMM(s)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%02d:%02d", mins/60, mins%60), nil
}
