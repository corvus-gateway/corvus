package compiler

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
)

// "Force HTTPS" still applies when the advanced configuration defines its own location /
// (common in NPM setups): the redirect moves to server level.
func TestForceSSLWithOwnRootLocation(t *testing.T) {
	c, st := renderPagesEnv(t)
	c.P.DataDir = filepath.ToSlash(t.TempDir()) // certificate files are written below it
	ctx := context.Background()
	cert := &store.Certificate{Name: "c", Kind: "custom", Domains: []string{"a.example.com"}, NotAfter: time.Now().Add(90 * 24 * time.Hour), Status: "valid"}
	if err := st.CreateCertificate(ctx, cert); err != nil {
		t.Fatal(err)
	}
	certDir := filepath.FromSlash(c.P.CertDir(cert.ID))
	os.MkdirAll(certDir, 0o755)
	os.WriteFile(filepath.Join(certDir, "fullchain.pem"), []byte("CERT"), 0o644)
	os.WriteFile(filepath.Join(certDir, "privkey.pem"), []byte("KEY"), 0o600)
	mk := func(d, adv string) int64 {
		h := &store.ProxyHost{Domains: []string{d}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true,
			CertificateID: &cert.ID, SSLForced: true, AdvancedConfig: adv}
		if err := st.SaveProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
		return h.ID
	}
	own := mk("a.example.com", "location / { proxy_pass http://app:80; }")
	plain := mk("b.example.com", "")
	dir := filepath.Join(t.TempDir(), "v1")
	if err := c.Render(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	read := func(id int64) string {
		b, err := os.ReadFile(filepath.Join(dir, "hosts", strconv.FormatInt(id, 10)+".conf"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	server := "\n    if ($corvus_https_redirect) { return 301 https://$host$request_uri; }\n"
	if conf := read(own); !strings.Contains(conf, server) || !strings.Contains(conf, `acme-challenge/") { set $corvus_https_redirect ""; }`) {
		t.Fatalf("own root location: no server-level redirect\n%s", conf)
	}
	if conf := read(plain); strings.Contains(conf, server) || !strings.Contains(conf, "        if ($corvus_https_redirect)") {
		t.Fatalf("plain host: redirect should stay in the locations\n%s", conf)
	}
}

// extractLocation returns the lines of a top-level nginx location block starting with header.
func extractLocation(t *testing.T, conf, header string) string {
	t.Helper()
	start := strings.Index(conf, header)
	if start < 0 {
		t.Fatalf("missing %q in rendered config\n%s", header, conf)
	}
	rest := conf[start:]
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return rest[:i+1]
			}
		}
	}
	t.Fatalf("unterminated block for %q\n%s", header, conf)
	return ""
}

// nginx drops server-level add_header inside any location that sets its own add_header,
// so @corvus_limited (Retry-After) and /__corvus/wait/ (Cache-Control) must repeat HSTS
// when Force HTTPS is active with a certificate.
func TestForceSSLHSTSInOwnHeaderLocations(t *testing.T) {
	c, st := renderPagesEnv(t)
	c.P.DataDir = filepath.ToSlash(t.TempDir())
	ctx := context.Background()
	cert := &store.Certificate{Name: "c", Kind: "custom", Domains: []string{"hsts.example.com"}, NotAfter: time.Now().Add(90 * 24 * time.Hour), Status: "valid"}
	if err := st.CreateCertificate(ctx, cert); err != nil {
		t.Fatal(err)
	}
	certDir := filepath.FromSlash(c.P.CertDir(cert.ID))
	os.MkdirAll(certDir, 0o755)
	os.WriteFile(filepath.Join(certDir, "fullchain.pem"), []byte("CERT"), 0o644)
	os.WriteFile(filepath.Join(certDir, "privkey.pem"), []byte("KEY"), 0o600)

	rl := &store.RateLimit{Name: "rl", RequestsPerSecond: 10, Burst: 5, StatusCode: 429, Enabled: true, ExemptCIDRs: []string{}}
	if err := st.SaveRateLimit(ctx, rl); err != nil {
		t.Fatal(err)
	}
	room := &store.Waitroom{Name: "event", Enabled: true, Capacity: 500, ActiveTTL: 120, GrantTTL: 30, QueueTTL: 120, Refresh: 15, FailMode: "open"}
	if err := st.SaveWaitroom(ctx, room); err != nil {
		t.Fatal(err)
	}

	mk := func(domain string, certID *int64, sslForced bool) int64 {
		h := &store.ProxyHost{
			Domains:       []string{domain},
			ForwardScheme: "http",
			ForwardHost:   "app",
			ForwardPort:   80,
			Enabled:       true,
			CertificateID: certID,
			SSLForced:     sslForced,
			RateLimitID:   &rl.ID,
			WaitroomID:    &room.ID,
			WaitroomPath:  "/",
		}
		if err := st.SaveProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
		return h.ID
	}

	forced := mk("forced.example.com", &cert.ID, true)
	unforced := mk("unforced.example.com", &cert.ID, false)
	noCert := mk("nocert.example.com", nil, false)

	dir := filepath.Join(t.TempDir(), "v1")
	if err := c.Render(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	read := func(id int64) string {
		b, err := os.ReadFile(filepath.Join(dir, "hosts", strconv.FormatInt(id, 10)+".conf"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	const (
		hstsLine       = `add_header Strict-Transport-Security "max-age=31536000" always;`
		retryAfterLine = `add_header Retry-After 1 always;`
		cacheLine      = `add_header Cache-Control "public, max-age=60" always;`
	)

	cases := []struct {
		name     string
		id       int64
		wantHSTS bool
	}{
		{"cert + Force HTTPS", forced, true},
		{"cert without Force HTTPS", unforced, false},
		{"no cert", noCert, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conf := read(tc.id)
			limited := extractLocation(t, conf, "location @corvus_limited {")
			wait := extractLocation(t, conf, "location ^~ /__corvus/wait/ {")

			if !strings.Contains(limited, retryAfterLine) {
				t.Errorf("@corvus_limited missing Retry-After:\n%s", limited)
			}
			if !strings.Contains(wait, cacheLine) {
				t.Errorf("/__corvus/wait/ missing Cache-Control:\n%s", wait)
			}
			if got := strings.Contains(limited, hstsLine); got != tc.wantHSTS {
				t.Errorf("@corvus_limited HSTS present = %v, want %v:\n%s", got, tc.wantHSTS, limited)
			}
			if got := strings.Contains(wait, hstsLine); got != tc.wantHSTS {
				t.Errorf("/__corvus/wait/ HSTS present = %v, want %v:\n%s", got, tc.wantHSTS, wait)
			}
		})
	}
}
