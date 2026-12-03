package validate

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"strings"

	"corvus/control/internal/store"
)

// MaxBackendCABytes bounds a host's private CA bundle (a few certificates).
const MaxBackendCABytes = 64 << 10

// backendTLS checks a host's backend certificate settings: the expected name is a host
// name or an IP address, and the CA bundle is PEM with nothing but certificates, each
// of which parses. The bundle is stored normalized (re-encoded), so what is written to
// the gateway's configuration directory is exactly what was checked.
func backendTLS(errs *Errors, h *store.ProxyHost) {
	b := &h.BackendTLS
	b.Name = strings.ToLower(strings.TrimSpace(b.Name))
	if b.Name != "" && net.ParseIP(b.Name) == nil && !upstreamRe.MatchString(b.Name) {
		errs.add("backend_tls.name", "invalid", "enter the host name (or IP address) the backend's certificate is issued for")
	}
	b.CA = strings.TrimSpace(b.CA)
	if b.CA == "" {
		return
	}
	if len(b.CA) > MaxBackendCABytes {
		errs.add("backend_tls.ca", "too_large", "the CA bundle must be at most %d KB", MaxBackendCABytes>>10)
		return
	}
	var out strings.Builder
	rest := []byte(b.CA)
	n := 0
	for {
		var blk *pem.Block
		blk, rest = pem.Decode(rest)
		if blk == nil {
			break
		}
		if blk.Type != "CERTIFICATE" {
			errs.add("backend_tls.ca", "invalid", "the CA bundle may contain certificates only (found %q)", blk.Type)
			return
		}
		if _, err := x509.ParseCertificate(blk.Bytes); err != nil {
			errs.add("backend_tls.ca", "invalid", "certificate %d of the CA bundle cannot be read", n+1)
			return
		}
		_ = pem.Encode(&out, &pem.Block{Type: "CERTIFICATE", Bytes: blk.Bytes})
		n++
	}
	if n == 0 || strings.TrimSpace(string(rest)) != "" {
		errs.add("backend_tls.ca", "invalid", "paste the CA certificate(s) in PEM format (-----BEGIN CERTIFICATE-----)")
		return
	}
	b.CA = out.String()
}
