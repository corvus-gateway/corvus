package compiler

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

// Rate limit policies: per-minute rates, delayed bursts and further policies for path
// prefixes of a host, applied in every location next to the host's own policy. Existing
// policies (per second, burst at once) render as before.
func TestRenderRateLimitPaths(t *testing.T) {
	c, st := renderPagesEnv(t)
	ctx := context.Background()
	save := func(rl *store.RateLimit) *store.RateLimit {
		t.Helper()
		rl.Enabled, rl.ExemptCIDRs = true, []string{}
		if rl.StatusCode == 0 {
			rl.StatusCode = 429
		}
		if err := st.SaveRateLimit(ctx, rl); err != nil {
			t.Fatal(err)
		}
		return rl
	}
	site := save(&store.RateLimit{Name: "site", RequestsPerSecond: 50, Burst: 100})
	login := save(&store.RateLimit{Name: "login", RequestsPerMinute: 10, Burst: 5, BurstMode: store.BurstDelay, BurstDelay: 2, MaxConnections: 3})
	slow := save(&store.RateLimit{Name: "slow", RequestsPerSecond: 2, Burst: 4, BurstMode: store.BurstDelay})
	other := save(&store.RateLimit{Name: "other", RequestsPerSecond: 2, StatusCode: 503})
	off := save(&store.RateLimit{Name: "off", RequestsPerSecond: 1})
	off.Enabled = false
	if err := st.SaveRateLimit(ctx, off); err != nil {
		t.Fatal(err)
	}
	h := &store.ProxyHost{Domains: []string{"a.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 8080, Enabled: true,
		RateLimitID: &site.ID, RateLimitPaths: []store.RateLimitPath{{Path: "/login", RateLimitID: login.ID}, {Path: "/api/v1.0", RateLimitID: slow.ID}, {Path: "/x", RateLimitID: off.ID}},
		Locations: []store.Location{{Path: "/static", ForwardHost: "files", ForwardPort: 80}}}
	if err := st.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	only := &store.ProxyHost{Domains: []string{"b.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 8080, Enabled: true,
		RateLimitPaths: []store.RateLimitPath{{Path: "/search", RateLimitID: other.ID}}}
	if err := st.SaveProxyHost(ctx, only); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "v1")
	if err := c.Render(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	main := read("nginx.conf")
	for _, w := range []string{
		"zone=corvus_rl" + strconv.FormatInt(site.ID, 10) + ":10m rate=50r/s;",
		// a security exception skipping the rate limit sets $corvus_rlx (corvus/rules.lua)
		`map "$corvus_rl` + strconv.FormatInt(site.ID, 10) + `_exempt$corvus_skip$corvus_rlx" $corvus_rl` + strconv.FormatInt(site.ID, 10) + `_key {`,
		"zone=corvus_rl" + strconv.FormatInt(login.ID, 10) + ":10m rate=10r/m;",
		`"login": 10r/m, burst 5`,
	} {
		if !strings.Contains(main, w) {
			t.Errorf("nginx.conf: missing %q", w)
		}
	}
	conf := read(filepath.Join("hosts", strconv.FormatInt(h.ID, 10)+".conf"))
	id := strconv.FormatInt(h.ID, 10)
	for _, w := range []string{
		`"~*^/login(?:[/;]|$)" "1";`,
		`"~*^/api/v1\.0(?:[/;]|$)" "1";`,
		`map "$corvus_rl` + strconv.FormatInt(login.ID, 10) + `_exempt$corvus_skip$corvus_rlx$corvus_rlp` + id + `_0_on" $corvus_rlp` + id + `_0_key {`,
		"limit_req_zone $corvus_rlp" + id + "_0_key zone=corvus_rlp" + id + "_0:2m rate=10r/m;",
		"limit_conn_zone $corvus_rlp" + id + "_0_key zone=corvus_clp" + id + "_0:2m;",
		"limit_req_zone $corvus_rlp" + id + "_1_key zone=corvus_rlp" + id + "_1:2m rate=2r/s;",
		"limit_req zone=corvus_rl" + strconv.FormatInt(site.ID, 10) + " burst=100 nodelay;",
		"limit_req zone=corvus_rlp" + id + "_0 burst=5 delay=2;",
		"limit_req zone=corvus_rlp" + id + "_1 burst=4;",
		"limit_conn corvus_clp" + id + "_0 3;",
	} {
		if !strings.Contains(conf, w) {
			t.Errorf("host: missing %q\n%s", w, conf)
		}
	}
	// every location carries the path limits (the custom location and "/")
	if n := strings.Count(conf, "limit_req zone=corvus_rlp"+id+"_0 "); n != 2 {
		t.Errorf("path limit in %d locations, want 2", n)
	}
	if strings.Contains(conf, "_2_key") || strings.Contains(conf, "corvus_rlp"+id+"_2") {
		t.Error("a disabled policy must not be rendered")
	}
	conf = read(filepath.Join("hosts", strconv.FormatInt(only.ID, 10)+".conf"))
	for _, w := range []string{"limit_req_status 503;", "error_page 503 = @corvus_limited;", "return 503 '{\"error\":\"rate_limited\""} {
		if !strings.Contains(conf, w) {
			t.Errorf("path policy only: missing %q", w)
		}
	}

	// policies with different status codes cannot share a host
	h.RateLimitPaths = append(h.RateLimitPaths, store.RateLimitPath{Path: "/y", RateLimitID: other.ID})
	if err := st.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	if err := c.Render(ctx, st, filepath.Join(t.TempDir(), "v2")); err == nil || !strings.Contains(err.Error(), "different status codes") {
		t.Fatalf("incompatible policies rendered: %v", err)
	}
}
