package compiler

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

// An advanced configuration that defines its own location / (common in NPM setups), or
// any other location (a regular-expression one takes requests over from the generated
// location /), does not turn off the host's rate limit, Basic auth or access queue on
// "/": they apply at server level as well, and the gateway's own locations opt out of
// Basic auth and the queue. A server-level directive the advanced configuration sets
// itself is left to it (nginx rejects a duplicate).
func TestRootLocationKeepsProtections(t *testing.T) {
	c, st := renderPagesEnv(t)
	ctx := context.Background()
	rl := &store.RateLimit{Name: "rl", RequestsPerSecond: 10, Burst: 5, MaxConnections: 20, StatusCode: 429, Enabled: true, ExemptCIDRs: []string{}}
	if err := st.SaveRateLimit(ctx, rl); err != nil {
		t.Fatal(err)
	}
	acl := &store.AccessList{Name: "office", Users: []store.AccessListUser{{Username: "bob", PasswordHash: "$2y$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"}}}
	if err := st.SaveAccessList(ctx, acl); err != nil {
		t.Fatal(err)
	}
	room := &store.Waitroom{Name: "event", Enabled: true, Capacity: 500, ActiveTTL: 120, GrantTTL: 30, QueueTTL: 120, Refresh: 15, FailMode: "open"}
	if err := st.SaveWaitroom(ctx, room); err != nil {
		t.Fatal(err)
	}
	mk := func(d, adv string) int64 {
		h := &store.ProxyHost{Domains: []string{d}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true,
			RateLimitID: &rl.ID, AccessListID: &acl.ID, WaitroomID: &room.ID, WaitroomPath: "/", AdvancedConfig: adv}
		if err := st.SaveProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
		return h.ID
	}
	own := mk("own.example.com", "location / { proxy_pass http://app:8080; }")
	ownAuth := mk("auth.example.com", "auth_basic \"Mine\";\nlimit_req_status 503;\nlocation / { proxy_pass http://app:8080; }")
	regex := mk("regex.example.com", "location ~ \\.php$ { proxy_pass http://app:9000; }")
	plain := mk("plain.example.com", "# location / { proxy_pass http://app:8080; }")
	dir := filepath.Join(t.TempDir(), "v1")
	if err := c.Render(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	conf := func(id int64) string { return readFile(t, filepath.Join(dir, "hosts", fmt.Sprintf("%d.conf", id))) }
	file := filepath.ToSlash(filepath.Join(dir, "access", fmt.Sprintf("%d.htpasswd", acl.ID)))

	o := conf(own)
	for _, w := range []string{
		"\n    limit_req zone=corvus_rl" + fmt.Sprint(rl.ID) + " burst=5 nodelay;\n    limit_req_status 429;\n",
		"\n    limit_conn corvus_cl" + fmt.Sprint(rl.ID) + " 20;\n    limit_conn_status 429;\n",
		"\n    auth_basic $corvus_auth;\n    auth_basic_user_file " + file + ";\n",
		"\n    set $corvus_room \"event\";\n    access_by_lua_block { require(\"corvus.waitroom\").access() }\n",
		// the gateway's own locations stay reachable
		"location ^~ /.well-known/acme-challenge/ {\n        auth_basic off;\n        access_by_lua_block { return }\n",
		"location = /__corvus/challenge/verify {\n        auth_basic off;\n        access_by_lua_block { return }\n",
		"location @corvus_e502 {\n        auth_basic off;\n        access_by_lua_block { return }\n",
		"location ^~ /__corvus/wait/ {",
	} {
		if !strings.Contains(o, w) {
			t.Errorf("own location /: missing %q\n%s", w, o)
		}
	}
	// ACME, challenge answers, the three error pages and both waiting room locations
	if n := strings.Count(o, "access_by_lua_block { return }"); n != 7 {
		t.Errorf("own location /: %d locations skip the queue, want 7\n%s", n, o)
	}
	if strings.Contains(o, "    location / {\n") {
		t.Errorf("own location /: generated location / must be left out\n%s", o)
	}

	a := conf(ownAuth)
	if strings.Contains(a, "\n    auth_basic $corvus_auth;") || strings.Contains(a, "\n    limit_req_status 429;") ||
		!strings.Contains(a, "\n    auth_basic_user_file "+file+";") || !strings.Contains(a, "\n    limit_req zone=corvus_rl") {
		t.Errorf("own server-level directives must be left to the advanced configuration\n%s", a)
	}

	// any other own location: server level too, and the generated location / keeps its guard
	r := conf(regex)
	for _, w := range []string{
		"\n    limit_req zone=corvus_rl" + fmt.Sprint(rl.ID) + " burst=5 nodelay;\n",
		"\n    auth_basic $corvus_auth;\n    auth_basic_user_file " + file + ";\n",
		"\n    set $corvus_room \"event\";\n    access_by_lua_block { require(\"corvus.waitroom\").access() }\n",
		"location ^~ /.well-known/acme-challenge/ {\n        auth_basic off;\n",
		"    location / {\n        limit_req zone=corvus_rl",
	} {
		if !strings.Contains(r, w) {
			t.Errorf("own regex location: missing %q\n%s", w, r)
		}
	}

	p := conf(plain)
	for _, d := range []string{"auth_basic off;", "access_by_lua_block { return }", "\n    auth_basic $corvus_auth;", "\n    limit_req zone="} {
		if strings.Contains(p, d) {
			t.Errorf("plain host: unexpected %q (protections stay in location /)\n%s", d, p)
		}
	}
}
