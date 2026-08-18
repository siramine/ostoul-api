package httpx

import (
	"net/url"
	"strings"
)

// OriginAllowed reports whether origin is in the allowlist (exact, case-insensitive).
// Entries ending in ":*" match any port on that scheme+host (e.g. http://localhost:*).
// Empty origin is never allowed when the allowlist is non-empty.
func OriginAllowed(origin string, allowed []string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" || len(allowed) == 0 {
		return false
	}
	for _, o := range allowed {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if strings.EqualFold(o, origin) {
			return true
		}
		if strings.HasSuffix(o, ":*") && originMatchesPortWildcard(o, origin) {
			return true
		}
	}
	return false
}

func originMatchesPortWildcard(pattern, origin string) bool {
	base := strings.TrimSuffix(pattern, ":*")
	pu, err := url.Parse(base)
	if err != nil || pu.Scheme == "" || pu.Hostname() == "" {
		return false
	}
	ou, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(pu.Scheme, ou.Scheme) && strings.EqualFold(pu.Hostname(), ou.Hostname())
}

// OriginHosts extracts host[:port] values from full origin URLs (or bare hosts)
// for use with coder/websocket OriginPatterns.
func OriginHosts(origins []string) []string {
	out := make([]string, 0, len(origins))
	seen := map[string]struct{}{}
	for _, raw := range origins {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		host := raw
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			host = u.Host
		} else if strings.Contains(raw, "://") {
			continue
		}
		key := strings.ToLower(host)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, host)
	}
	return out
}
