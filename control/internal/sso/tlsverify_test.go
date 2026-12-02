package sso

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// The client for the identity provider verifies its certificate: discovery, token and
// JWKS requests to an endpoint with an untrusted certificate fail in the TLS handshake
// and never reach it (no client secret, no authorization code is sent). Plain http is
// refused for anything but a localhost issuer.
func TestIdPCertificateVerified(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()

	c := NewHTTPClient(srv.URL) // issuer on 127.0.0.1: loopback is allowed, the certificate still counts
	req, _ := http.NewRequest("POST", srv.URL+"/token", strings.NewReader("client_secret=s3cret&code=abc"))
	req.SetBasicAuth("client", "s3cret")
	_, err := c.Do(req)
	if err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("untrusted IdP certificate must be refused: %v", err)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("%d request(s) reached an IdP whose certificate failed verification", n)
	}

	// http to a non-local host is refused before any connection
	pub := NewHTTPClient("https://idp.example.com")
	if _, err := pub.Get("http://idp.example.com/.well-known/openid-configuration"); err == nil || !strings.Contains(err.Error(), "non-https") {
		t.Fatalf("plain http to the IdP must be refused: %v", err)
	}
}
