package compiler

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

// Headers a visitor could use to choose the client address an application sees, or the
// URL it routes by (bypassing path rules), never reach the upstream as sent.
func TestProxyHostOverridesClientHeaders(t *testing.T) {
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
	h := &store.ProxyHost{Domains: []string{"app.example.com"}, ForwardScheme: "http",
		ForwardHost: "app", ForwardPort: 8080, Enabled: true}
	if err := st.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "v1")
	if err := c.Render(ctx, st, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "hosts", "1.conf"))
	if err != nil {
		t.Fatal(err)
	}
	hc := string(b)
	for _, want := range []string{
		"proxy_set_header True-Client-IP $remote_addr;",
		"proxy_set_header X-Client-IP $remote_addr;",
		"proxy_set_header X-Cluster-Client-IP $remote_addr;",
		"proxy_set_header CF-Connecting-IP $remote_addr;",
		`proxy_set_header X-Original-URL "";`,
		`proxy_set_header X-Rewrite-URL "";`,
	} {
		if !strings.Contains(hc, want) {
			t.Errorf("host config lacks %q", want)
		}
	}
}
