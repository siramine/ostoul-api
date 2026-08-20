package telemetry

import (
	"encoding/json"
	"sort"
	"strings"
)

// Fault attribute aliases (Traccar / OBD / Teltonika). First matching key wins.
var faultAttrKeys = []string{
	"dtcs", "dtc", "faultCodes", "fault_codes", "obdDtc", "obd_dtc",
	"diagnosticCodes", "troubleCodes", "trouble_codes", "io281",
}

// FaultCodes extracts normalized uppercase fault/DTC codes from position attributes.
// ok is false when no fault-related key is present (leave previous VCS codes unchanged).
// ok is true with an empty slice when a key is present but cleared.
func FaultCodes(attrs map[string]any) (codes []string, ok bool) {
	if attrs == nil {
		return nil, false
	}
	var raw any
	found := false
	for _, key := range faultAttrKeys {
		if v, exists := lookupAttr(attrs, key); exists {
			raw = v
			found = true
			break
		}
	}
	if !found {
		return nil, false
	}
	return normalizeFaultCodes(raw), true
}

func normalizeFaultCodes(raw any) []string {
	if raw == nil {
		return nil
	}
	seen := map[string]struct{}{}
	var add func(string)
	add = func(s string) {
		s = strings.ToUpper(strings.TrimSpace(s))
		s = strings.Trim(s, ",;")
		if s == "" || s == "NULL" || s == "NONE" || s == "OK" {
			return
		}
		// Split combined payloads "P0300,P0420"
		if strings.ContainsAny(s, ",;| ") {
			for _, part := range strings.FieldsFunc(s, func(r rune) bool {
				return r == ',' || r == ';' || r == '|' || r == ' '
			}) {
				add(part)
			}
			return
		}
		if len(s) > 32 {
			s = s[:32]
		}
		seen[s] = struct{}{}
	}

	switch v := raw.(type) {
	case string:
		add(v)
	case []string:
		for _, s := range v {
			add(s)
		}
	case []any:
		for _, item := range v {
			switch t := item.(type) {
			case string:
				add(t)
			case map[string]any:
				if c, ok := t["code"].(string); ok {
					add(c)
				} else if c, ok := t["dtc"].(string); ok {
					add(c)
				}
			default:
				b, err := json.Marshal(t)
				if err == nil {
					add(strings.Trim(string(b), `"`))
				}
			}
		}
	case map[string]any:
		if c, ok := v["code"].(string); ok {
			add(c)
		} else if c, ok := v["dtc"].(string); ok {
			add(c)
		}
	default:
		add(strings.TrimSpace(toStringish(v)))
	}

	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

func toStringish(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return strings.Trim(string(b), `"`)
	}
}

// FaultCodesEqual reports whether two normalized code sets are identical.
func FaultCodesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// FaultCodesDiff returns codes added and removed when moving from prev → next.
func FaultCodesDiff(prev, next []string) (added, removed []string) {
	prevSet := map[string]struct{}{}
	for _, c := range prev {
		prevSet[c] = struct{}{}
	}
	nextSet := map[string]struct{}{}
	for _, c := range next {
		nextSet[c] = struct{}{}
		if _, ok := prevSet[c]; !ok {
			added = append(added, c)
		}
	}
	for _, c := range prev {
		if _, ok := nextSet[c]; !ok {
			removed = append(removed, c)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}
