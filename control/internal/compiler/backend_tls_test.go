package compiler

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
)

func testCAPEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// HTTPS backends: a host with verification on renders proxy_ssl_verify with the trusted
// CAs, the expected name and a minimum TLS version; a host with verification off (every
// host from before the setting) renders exactly what it did before.
func TestRenderBackendTLS(t *testing.T) {
	ctx := context.Background()
	testCA := testCAPEM(t)
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "corvus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := Paths{DataDir: filepath.ToSlash(dir), LuaDir: "/opt/corvus/lua", HTMLDir: "/opt/corvus/html", MimeTypes: "mime.types",
		Resolver: "127.0.0.11", HTTPPort: 80, HTTPSPort: 443, StatusPort: 9180, ACMEPort: 9181, AdminPort: 9443,
		ConsoleCert: "/data/certs/default/fullchain.pem"}
	c := &Compiler{P: p, HostGateway: func() string { return "172.18.0.1" }, Self: func(h string) bool { return h == "corvus" },
		Hosts: func() map[string]string { return map[string]string{"nas.extra": "10.9.9.9"} }}
	on := store.BackendTLS{Verify: true}
	save := func(h *store.ProxyHost) {
		t.Helper()
		h.Enabled = true
		if err := st.SaveProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	// 1: verification off (as migrated), https
	save(&store.ProxyHost{Domains: []string{"off.example.com"}, ForwardScheme: "https", ForwardHost: "app.internal", ForwardPort: 443})
	// 2: on, public CAs, the forward host as the name
	save(&store.ProxyHost{Domains: []string{"on.example.com"}, ForwardScheme: "https", ForwardHost: "app.internal", ForwardPort: 443, BackendTLS: on})
	// 3: on, IP forward host with an expected name and an own CA; a pool
	save(&store.ProxyHost{Domains: []string{"ca.example.com"}, ForwardScheme: "https", ForwardHost: "10.0.0.5", ForwardPort: 8443,
		ExtraTargets: []store.Target{{ForwardHost: "10.0.0.6", ForwardPort: 8443}},
		BackendTLS:   store.BackendTLS{Verify: true, Name: "app.corp.example", CA: testCA}})
	// 4: on, but the backend is plain http: nothing to verify; its https location is verified
	save(&store.ProxyHost{Domains: []string{"loc.example.com"}, ForwardScheme: "http", ForwardHost: "web", ForwardPort: 80, BackendTLS: on,
		Locations: []store.Location{
			{Path: "/api", ForwardScheme: "https", ForwardHost: "api.internal", ForwardPort: 443},
			{Path: "/own", ForwardScheme: "https", ForwardHost: "own.internal", ForwardPort: 443,
				AdvancedConfig: "proxy_ssl_trusted_certificate /data/my-ca.pem;\nproxy_ssl_verify_depth 5;"}}})
	// 5: on, the host's advanced configuration sets the protocols for the whole host
	save(&store.ProxyHost{Domains: []string{"adv.example.com"}, ForwardScheme: "https", ForwardHost: "app.internal", ForwardPort: 443, BackendTLS: on,
		AdvancedConfig: "proxy_ssl_protocols TLSv1.3;"})
	// 6: on, the admin console itself (self-signed default certificate)
	save(&store.ProxyHost{Domains: []string{"console.example.com"}, ForwardScheme: "https", ForwardHost: "corvus", ForwardPort: 9443, BackendTLS: on})
	// 7: on, a name from the static hosts file: connects to the address, expects the name
	save(&store.ProxyHost{Domains: []string{"static.example.com"}, ForwardScheme: "https", ForwardHost: "nas.extra", ForwardPort: 443, BackendTLS: on})
	// 8: on, IP forward host without a name: the address is what the certificate must carry
	save(&store.ProxyHost{Domains: []string{"ip.example.com"}, ForwardScheme: "https", ForwardHost: "10.0.0.7", ForwardPort: 443, BackendTLS: on})

	out := filepath.Join(dir, "v1")
	if err := c.Render(ctx, st, out); err != nil {
		t.Fatal(err)
	}
	read := func(id string) string {
		b, err := os.ReadFile(filepath.Join(out, "hosts", id+".conf"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	has := func(id, conf string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(conf, w) {
				t.Errorf("host %s: %q missing:\n%s", id, w, conf)
			}
		}
	}

	off := read("1")
	has("1", off, "proxy_ssl_server_name on;", "proxy_ssl_name app.internal;")
	for _, d := range []string{"proxy_ssl_verify", "proxy_ssl_trusted_certificate", "proxy_ssl_protocols"} {
		if strings.Contains(off, d) {
			t.Errorf("verification off must render as before, found %s:\n%s", d, off)
		}
	}

	has("2", read("2"), "proxy_ssl_server_name on;", "proxy_ssl_name app.internal;", "proxy_ssl_verify on;", "proxy_ssl_verify_depth 3;",
		"proxy_ssl_trusted_certificate "+DefaultCABundle+";", "proxy_ssl_protocols TLSv1.2 TLSv1.3;")

	caFile := filepath.ToSlash(filepath.Join(out, "backend-ca", "3.pem"))
	has("3", read("3"), "proxy_ssl_name app.corp.example;", "proxy_ssl_verify on;", "proxy_ssl_trusted_certificate "+caFile+";")
	if b, err := os.ReadFile(caFile); err != nil || string(b) != testCA {
		t.Errorf("own CA bundle not written to the version directory: %q %v", b, err)
	}

	loc := read("4")
	if n := strings.Count(loc, "proxy_ssl_verify on;"); n != 2 {
		t.Errorf("host 4: %d verified locations, want the two https ones:\n%s", n, loc)
	}
	has("4", loc, "proxy_ssl_name api.internal;", "proxy_ssl_name own.internal;", "proxy_ssl_trusted_certificate /data/my-ca.pem;", "proxy_ssl_verify_depth 5;")
	if n := strings.Count(loc, "proxy_ssl_trusted_certificate"); n != 2 { // /api: ours; /own: the operator's only
		t.Errorf("host 4: %d proxy_ssl_trusted_certificate, want 2 (no duplicate in /own):\n%s", n, loc)
	}
	if n := strings.Count(loc, "proxy_ssl_verify_depth"); n != 2 {
		t.Errorf("host 4: %d proxy_ssl_verify_depth, want 2:\n%s", n, loc)
	}

	adv := read("5")
	has("5", adv, "proxy_ssl_verify on;", "proxy_ssl_protocols TLSv1.3;")
	if strings.Contains(adv, "proxy_ssl_protocols TLSv1.2 TLSv1.3;") {
		t.Errorf("host 5: the operator's host-wide protocols must not be overridden in the location:\n%s", adv)
	}

	has("6", read("6"), "CORVUS_CONSOLE_KEY", "proxy_ssl_name localhost;", "proxy_ssl_verify on;", "proxy_ssl_trusted_certificate /data/certs/default/fullchain.pem;")
	has("7", read("7"), "server 10.9.9.9:443", "proxy_ssl_name nas.extra;", "proxy_ssl_verify on;")
	has("8", read("8"), "proxy_ssl_name 10.0.0.7;", "proxy_ssl_verify on;")

	// CABundle from the environment replaces the image's default
	c.P.CABundle = "/etc/ssl/custom.pem"
	out2 := filepath.Join(dir, "v2")
	if err := c.Render(ctx, st, out2); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(out2, "hosts", "2.conf"))
	if !strings.Contains(string(b), "proxy_ssl_trusted_certificate /etc/ssl/custom.pem;") {
		t.Errorf("CABundle not used:\n%s", b)
	}
	if c.VerifyName(store.BackendTLS{}, "127.0.0.1") != "172.18.0.1" || c.VerifyName(store.BackendTLS{Name: "x.example"}, "app") != "x.example" || c.VerifyName(store.BackendTLS{}, "nas.extra") != "nas.extra" {
		t.Error("VerifyName")
	}
	if !c.ConsoleTarget("corvus", 9443) || c.ConsoleTarget("corvus", 443) || c.ConsoleTarget("other", 9443) {
		t.Error("ConsoleTarget")
	}
}
