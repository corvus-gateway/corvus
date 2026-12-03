package api

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The certificate check for HTTPS backends through the API: a host created without the
// setting verifies (the secure default); an update without it keeps what is stored; it
// can be turned off explicitly; the rendered configuration follows.
func TestProxyHostBackendTLS(t *testing.T) {
	e := newFullEnv(t)
	n := 0
	conf := func(id int64) string {
		t.Helper()
		n++
		dir := filepath.Join(t.TempDir(), "render", itoa(int64(n)))
		if err := e.s.Deployer.Compiler.Render(context.Background(), e.s.Store, dir); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "hosts", itoa(id)+".conf"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tlsOf := func(m map[string]any) map[string]any {
		t.Helper()
		b, _ := m["backend_tls"].(map[string]any)
		if b == nil {
			t.Fatalf("no backend_tls in %v", m)
		}
		return b
	}
	host := func(extra map[string]any) map[string]any {
		m := map[string]any{"domains": []string{"new.example.com"}, "forward_scheme": "https", "forward_host": "app.internal", "forward_port": 443}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	created := objOf(t, e.must(201, "POST", "/api/proxy-hosts", host(nil)), "proxy_host")
	hid := int64(created["id"].(float64))
	if tlsOf(created)["verify"] != true {
		t.Fatalf("a new host must verify its HTTPS backend: %v", created["backend_tls"])
	}
	if c := conf(hid); !strings.Contains(c, "proxy_ssl_verify on;") || !strings.Contains(c, "proxy_ssl_name app.internal;") {
		t.Fatalf("not rendered:\n%s", c)
	}

	// update without the field: unchanged
	upd := objOf(t, e.must(200, "PUT", "/api/proxy-hosts/"+itoa(hid), host(map[string]any{"notes": "x"})), "proxy_host")
	if tlsOf(upd)["verify"] != true {
		t.Fatalf("update without backend_tls changed it: %v", upd["backend_tls"])
	}

	// explicit opt-out: rendered as before the setting existed
	upd = objOf(t, e.must(200, "PUT", "/api/proxy-hosts/"+itoa(hid), host(map[string]any{"backend_tls": map[string]any{"verify": false}})), "proxy_host")
	if tlsOf(upd)["verify"] != false {
		t.Fatalf("opt-out not stored: %v", upd["backend_tls"])
	}
	if c := conf(hid); strings.Contains(c, "proxy_ssl_verify") || !strings.Contains(c, "proxy_ssl_name app.internal;") {
		t.Fatalf("opt-out still verifies:\n%s", c)
	}
	// ... and it is what the host list shows
	got := e.must(200, "GET", "/api/proxy-hosts/"+itoa(hid), nil)
	if tlsOf(got)["verify"] != false {
		t.Fatalf("GET: %v", got["backend_tls"])
	}

	// invalid settings are refused with the field name
	w, _ := e.do("PUT", "/api/proxy-hosts/"+itoa(hid), host(map[string]any{
		"backend_tls": map[string]any{"verify": true, "ca": "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----"}}), withCookie(e.cookie), withCSRF())
	if w.Code != 422 || !strings.Contains(w.Body.String(), "backend_tls.ca") {
		t.Fatalf("bad CA: %d %s", w.Code, w.Body.String())
	}
}
