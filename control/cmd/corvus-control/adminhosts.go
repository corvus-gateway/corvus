package main

import (
	"log/slog"
	"net"
	"strings"

	"corvus/control/internal/validate"
)

// adminHosts builds the DNS/IP list for the self-signed console certificate.
// The default pair always comes first; the rest comes from CORVUS_ADMIN_HOSTS.
// An entry must be a bare host name or IP address: a scheme, port or path would
// end up in the certificate as a DNS name that can never match, so it is left
// out with a warning naming what to remove.
func adminHosts(raw string, log *slog.Logger) []string {
	hosts := []string{"localhost", "127.0.0.1"}
	for _, entry := range strings.Split(raw, ",") {
		h := strings.ToLower(strings.TrimSpace(entry))
		if h == "" {
			continue
		}
		if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
			h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
		}
		if net.ParseIP(h) != nil || validate.Domain(h) {
			hosts = append(hosts, h)
			continue
		}
		log.Warn("ignoring CORVUS_ADMIN_HOSTS entry that is not a host name or IP address",
			"entry", entry, "hint", adminHostHint(h))
	}
	return hosts
}

func adminHostHint(s string) string {
	switch {
	case strings.Contains(s, "://"):
		return "enter only the host name or IP address, without http:// or https://"
	case strings.Contains(s, "/"):
		return "enter only the host name or IP address, without a path"
	case strings.Contains(s, ":"):
		return "enter only the host name or IP address, without a port"
	default:
		return "use a host name or IP address"
	}
}
