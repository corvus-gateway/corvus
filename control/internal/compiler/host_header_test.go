package compiler

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"corvus/control/internal/store"
)

// A proxied request must reach the upstream with the Host header the client sent,
// port included (#887). nginx's $host drops the port, so a browser Origin of
// "https://gateway.example.com:8443" no longer matched the forwarded Host and the
// self-proxied admin console answered 403 csrf.
func TestProxyHostKeepsTheClientPort(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "corvus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := Paths{DataDir: filepath.ToSlash(dir), LuaDir: "/opt/corvus/lua", HTMLDir: "/opt/corvus/html", MimeTypes: "mime.types",
		Resolver: "127.0.0.11", HTTPPort: 80, HTTPSPort: 443, StatusPort: 9180, ACMEPort: 9181}
	c := &Compiler{P: p,
		Hosts:       func() map[string]string { return map[string]string{} },
		HostGateway: func() string { return "172.18.0.1" }}

	h := &store.ProxyHost{Domains: []string{"gateway.example.com"}, ForwardScheme: "http",
		ForwardHost: "127.0.0.1", ForwardPort: 8443, Enabled: true}
	if err := st.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "v1")
	if err := c.Render(ctx, st, out); err != nil {
		t.Fatal(err)
	}
	hostConf, err := os.ReadFile(filepath.Join(out, "hosts", "1.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if hc := string(hostConf); !regexp.MustCompile(`proxy_set_header Host \$corvus_proxy_host;`).MatchString(hc) {
		t.Errorf("host config does not forward Host through $corvus_proxy_host (the client's host with its port):\n%s", hc)
	}
	nconf, err := os.ReadFile(filepath.Join(out, "nginx.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^\s*map \$http_host \$corvus_proxy_host \{`).MatchString(string(nconf)) {
		t.Errorf("nginx.conf has no map from $http_host to $corvus_proxy_host")
	}
	// The name must stay nginx's validated $host; only a numeric port comes from the
	// raw header, and everything else falls back to $host.
	if !regexp.MustCompile(`(?m)^\s*default\s+\$host;`).MatchString(string(nconf)) {
		t.Errorf("the $corvus_proxy_host map must default to $host")
	}
	if !regexp.MustCompile(`(?m)^\s*"~:\(\?<corvus_proxy_port>\[0-9\]\{1,5\}\)\$"\s+\$host:\$corvus_proxy_port;`).MatchString(string(nconf)) {
		t.Errorf("the $corvus_proxy_host map must take only a numeric port from $http_host and keep the name from $host")
	}
	// No template may `set` the map's variable: a server-level set overrides the map, which
	// is how the first version of this change forwarded the first domain instead.
	for name, text := range map[string]string{"nginx.conf": string(nconf), "hosts/1.conf": string(hostConf)} {
		if regexp.MustCompile(`set \$corvus_proxy_host\b`).MatchString(text) {
			t.Errorf("%s sets $corvus_proxy_host, which overrides the map", name)
		}
	}
	if regexp.MustCompile(`(?m)^\s*default\s+\$http_host;`).MatchString(string(nconf)) {
		t.Errorf("the raw $http_host must never be forwarded as is")
	}
}
