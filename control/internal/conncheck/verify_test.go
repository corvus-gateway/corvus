package conncheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// With verification (a host that verifies its backend), the check fails on a certificate
// that is not trusted or has another name, as the gateway will; without it, it passes.
func TestCheckVerify(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate()) // issued for 127.0.0.1, ::1 and example.com
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		v    *Verify
		host string
		kind string // "" = ok
	}{
		{"off", nil, "127.0.0.1", ""},
		{"system CAs do not know the certificate", &Verify{}, "127.0.0.1", KindCertificate},
		{"own CA, address in the certificate", &Verify{Roots: roots}, "127.0.0.1", ""},
		{"own CA, expected name in the certificate", &Verify{Roots: roots, Name: "example.com"}, "127.0.0.1", ""},
		{"own CA, another name", &Verify{Roots: roots, Name: "other.example.net"}, "127.0.0.1", KindCertificate},
	} {
		c := &Checker{Verify: tc.v}
		r := c.Check(ctx, "https", tc.host, port)
		if (tc.kind == "") != r.OK || r.Kind != tc.kind {
			t.Errorf("%s: %+v", tc.name, r)
		}
	}
	// TLS 1.2 is the minimum the check offers, verified or not
	old := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	old.TLS = &tls.Config{MaxVersion: tls.VersionTLS11} // #nosec G402 -- a backend that only speaks an obsolete version
	old.StartTLS()
	defer old.Close()
	if r := (&Checker{}).Check(ctx, "https", "127.0.0.1", old.Listener.Addr().(*net.TCPAddr).Port); r.OK || r.Kind != KindTLS {
		t.Errorf("TLS 1.1 backend: %+v", r)
	}
}
