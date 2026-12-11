package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConsoleVisitorAddress(t *testing.T) {
	p := NewConsoleProxies([]string{"10.9.0.0/16"}, "gw-key")
	p.local = func(ip net.IP) bool { return ip.IsLoopback() || ip.Equal(net.ParseIP("172.20.0.5")) }
	s := &Server{Proxies: p}
	var seen string
	h := s.realIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = clientIP(r) }))

	cases := []struct {
		name, peer, key, xff, want string
	}{
		{"direct, header ignored", "192.168.1.50:5000", "", "1.2.3.4", "192.168.1.50"},
		{"own gateway over loopback", "127.0.0.1:4000", "gw-key", "203.0.113.7", "203.0.113.7"},
		{"own gateway via container address", "172.20.0.5:4000", "gw-key", "203.0.113.8", "203.0.113.8"},
		{"stream to the console: local peer without key", "172.20.0.5:4000", "", "203.0.113.8", "172.20.0.5"},
		{"local peer with a wrong key", "127.0.0.1:4000", "guess", "203.0.113.8", "127.0.0.1"},
		{"key from a non-local peer is not enough", "192.168.1.50:5000", "gw-key", "203.0.113.8", "192.168.1.50"},
		{"trusted proxy, spoofed left entry skipped", "10.9.1.1:80", "", "6.6.6.6, 203.0.113.9", "203.0.113.9"},
		{"chain of trusted proxies", "10.9.1.1:80", "", "203.0.113.10, 10.9.2.2", "203.0.113.10"},
		{"trusted peer without header", "10.9.1.1:80", "", "", "10.9.1.1"},
		{"malformed entry", "127.0.0.1:4000", "gw-key", "junk", "127.0.0.1"},
		{"ipv6 visitor", "[::1]:4000", "gw-key", "2001:db8::1", "2001:db8::1"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.RemoteAddr = c.peer
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if c.key != "" {
			r.Header.Set(GatewayKeyHeader, c.key)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if seen != c.want {
			t.Errorf("%s: got %q, want %q", c.name, seen, c.want)
		}
	}
}

// Behind the gateway, the admin allowlist checks the visitor, not the loopback peer.
func TestAdminAllowSeesVisitorBehindGateway(t *testing.T) {
	e := newTestEnv(t)
	e.s.Proxies = NewConsoleProxies(nil, "gw-key")
	ctx := context.Background()
	n, _ := e.s.Store.Network(ctx)
	n.AdminAllow = []string{"192.0.2.0/24"}
	if err := e.s.Store.SetNetwork(ctx, n); err != nil {
		t.Fatal(err)
	}
	h := e.s.Handler()
	for _, c := range []struct {
		xff  string
		want int
	}{{"198.51.100.1", 403}, {"192.0.2.10", 200}} {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.RemoteAddr = "127.0.0.1:4000"
		r.Header.Set("X-Forwarded-For", c.xff)
		r.Header.Set(GatewayKeyHeader, "gw-key")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("visitor %s: %d, want %d", c.xff, w.Code, c.want)
		}
	}
}

// Cookies get Secure when the console serves TLS, or when a trusted proxy in front says
// the browser is on HTTPS (CORVUS_ADMIN_TLS=false behind a TLS-ending proxy).
func TestSecureCookieBehindTrustedProxy(t *testing.T) {
	p := NewConsoleProxies([]string{"10.9.0.0/16"}, "gw-key")
	p.local = func(ip net.IP) bool { return ip.IsLoopback() }
	cases := []struct {
		name, peer, key, proto string
		tlsOn, want            bool
	}{
		{"console TLS", "192.168.1.50:5000", "", "", true, true},
		{"plain HTTP, no proxy", "192.168.1.50:5000", "", "", false, false},
		{"untrusted peer claiming https", "192.168.1.50:5000", "", "https", false, false},
		{"trusted proxy on https", "10.9.1.1:80", "", "https", false, true},
		{"trusted proxy, first entry decides", "10.9.1.1:80", "", "HTTPS, http", false, true},
		{"trusted proxy on http", "10.9.1.1:80", "", "http", false, false},
		{"own gateway on https", "127.0.0.1:4000", "gw-key", "https", false, true},
		{"local stream without the gateway key", "127.0.0.1:4000", "", "https", false, false},
	}
	for _, c := range cases {
		s := &Server{Proxies: p, SecureCookie: c.tlsOn}
		var got bool
		h := s.realIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = s.secureCookie(r) }))
		r := httptest.NewRequest("POST", "/api/auth/login", nil)
		r.RemoteAddr = c.peer
		if c.proto != "" {
			r.Header.Set("X-Forwarded-Proto", c.proto)
		}
		if c.key != "" {
			r.Header.Set(GatewayKeyHeader, c.key)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != c.want {
			t.Errorf("%s: secure=%v, want %v", c.name, got, c.want)
		}
	}
}

// Behind a trusted TLS-ending proxy (CORVUS_ADMIN_TLS=false), the SSO callback URL given
// to the IdP is https, like the cookies (#877); an untrusted peer cannot make it so.
func TestSSORedirectURIBehindTrustedProxy(t *testing.T) {
	p := NewConsoleProxies([]string{"10.9.0.0/16"}, "")
	p.local = func(ip net.IP) bool { return false }
	s := &Server{Proxies: p}
	for _, c := range []struct{ peer, want string }{
		{"10.9.1.1:80", "https://console.example/api/auth/oidc/callback"},
		{"192.168.1.50:5000", "http://console.example/api/auth/oidc/callback"},
	} {
		var got string
		h := s.realIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = s.ssoRedirectURI(r) }))
		r := httptest.NewRequest("GET", "http://console.example/api/settings/sso", nil)
		r.RemoteAddr = c.peer
		r.Header.Set("X-Forwarded-Proto", "https")
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != c.want {
			t.Errorf("peer %s: got %q, want %q", c.peer, got, c.want)
		}
	}
}
