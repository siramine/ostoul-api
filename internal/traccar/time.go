package traccar

import (
	"encoding/json"
	"strings"
	"time"
)

// TraccarTime parses Traccar timestamp strings, including non-RFC3339 "+0000" zones.
type TraccarTime struct {
	time.Time
}

func (t TraccarTime) IsZero() bool { return t.Time.IsZero() }

func (t TraccarTime) UTC() time.Time { return t.Time.UTC() }

func (t *TraccarTime) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		t.Time = time.Time{}
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		t.Time = time.Time{}
		return nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000+0000",
		"2006-01-02T15:04:05.000000+0000",
		"2006-01-02T15:04:05+0000",
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
	}
	var last error
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, s)
		if err == nil {
			t.Time = parsed
			return nil
		}
		last = err
	}
	// Normalize "+0000" → "+00:00" then retry RFC3339 family.
	if len(s) >= 5 && (s[len(s)-5] == '+' || s[len(s)-5] == '-') && s[len(s)-2] != ':' {
		fixed := s[:len(s)-2] + ":" + s[len(s)-2:]
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
			parsed, err := time.Parse(layout, fixed)
			if err == nil {
				t.Time = parsed
				return nil
			}
			last = err
		}
	}
	return last
}

func (t TraccarTime) MarshalJSON() ([]byte, error) {
	if t.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(t.Time.UTC().Format(time.RFC3339Nano))
}
