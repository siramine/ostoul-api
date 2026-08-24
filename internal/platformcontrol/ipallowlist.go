package platformcontrol

import (
	"net"
	"strings"
)

// IPPermitted reports whether ip matches any entry in list (CIDR or single IP).
// Empty list permits all addresses.
func IPPermitted(ip net.IP, list []string) bool {
	if len(list) == 0 || ip == nil {
		return true
	}
	for _, entry := range list {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			_, network, err := net.ParseCIDR(entry)
			if err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if ip.Equal(net.ParseIP(entry)) {
			return true
		}
	}
	return false
}

// ParseClientIP returns the first IP from X-Forwarded-For or RemoteAddr host.
func ParseClientIP(xForwardedFor, remoteAddr string) net.IP {
	if xff := strings.TrimSpace(xForwardedFor); xff != "" {
		parts := strings.Split(xff, ",")
		return net.ParseIP(strings.TrimSpace(parts[0]))
	}
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if i := strings.LastIndex(host, ":"); i > 0 && strings.Count(host, ":") == 1 {
		host = host[:i]
	}
	return net.ParseIP(host)
}
