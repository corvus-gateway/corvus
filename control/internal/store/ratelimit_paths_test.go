package store

import (
	"context"
	"strings"
	"testing"
)

// Policies stored before migration 0039 keep a per-second rate with the burst served at
// once; the new fields round-trip, and a policy used only for a path of a host counts as
// used (listed, not deletable).
func TestRateLimitOptionsAndPaths(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	t0 := now()
	if _, err := s.q.ExecContext(ctx, `INSERT INTO rate_limits(name, requests_per_second, burst, created_at, updated_at) VALUES (?,?,?,?,?)`,
		"legacy", 10, 20, t0, t0); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListRateLimits(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	if r := list[0]; r.RequestsPerMinute != 0 || r.BurstMode != BurstNoDelay || r.Rate() != "10r/s" || r.BurstArgs() != " burst=20 nodelay" {
		t.Fatalf("legacy policy: %+v", r)
	}
	rl := &RateLimit{Name: "login", RequestsPerMinute: 30, Burst: 5, BurstMode: BurstDelay, BurstDelay: 2, StatusCode: 429, Enabled: true, ExemptCIDRs: []string{}}
	if err := s.SaveRateLimit(ctx, rl); err != nil {
		t.Fatal(err)
	}
	got, err := s.RateLimitByID(ctx, rl.ID)
	if err != nil || got.RequestsPerMinute != 30 || got.BurstMode != BurstDelay || got.BurstDelay != 2 || got.Hosts != 0 {
		t.Fatalf("round trip: %+v %v", got, err)
	}

	if _, err := s.q.ExecContext(ctx, `INSERT INTO proxy_hosts(domains, forward_host, forward_port, created_at, updated_at) VALUES (?,?,?,?,?)`,
		`["legacy.example.com"]`, "app", 80, t0, t0); err != nil {
		t.Fatal(err)
	}
	hosts, err := s.ListProxyHosts(ctx)
	if err != nil || len(hosts) != 1 || hosts[0].RateLimitPaths == nil || len(hosts[0].RateLimitPaths) != 0 {
		t.Fatalf("legacy host: %+v %v", hosts, err)
	}
	h := &hosts[0]
	h.RateLimitPaths = []RateLimitPath{{Path: "/login", RateLimitID: rl.ID}}
	if err := s.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProxyHostByID(ctx, h.ID); len(got.RateLimitPaths) != 1 || got.RateLimitPaths[0] != h.RateLimitPaths[0] {
		t.Fatalf("paths round trip: %+v", got.RateLimitPaths)
	}
	if got, _ := s.RateLimitByID(ctx, rl.ID); got.Hosts != 1 {
		t.Fatalf("hosts using the policy: %d", got.Hosts)
	}
	if err := s.DeleteRateLimit(ctx, rl.ID); err == nil || !strings.Contains(err.Error(), "used by 1") {
		t.Fatalf("delete of a policy used for a path: %v", err)
	}
	h.RateLimitID = &rl.ID // host policy and path policy at once: still one host
	if err := s.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.RateLimitByID(ctx, rl.ID); got.Hosts != 1 {
		t.Fatalf("hosts using the policy: %d", got.Hosts)
	}
}
