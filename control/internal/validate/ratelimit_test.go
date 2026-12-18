package validate

import (
	"strings"
	"testing"

	"corvus/control/internal/store"
)

func validRateLimit() store.RateLimit {
	return store.RateLimit{Name: "api", RequestsPerSecond: 10, Burst: 20, MaxConnections: 5, StatusCode: 429}
}

func TestRateLimitValid(t *testing.T) {
	r := validRateLimit()
	if err := RateLimit(&r); err != nil {
		t.Fatal(err)
	}
}

func TestRateLimitNormalizes(t *testing.T) {
	r := validRateLimit()
	r.Name, r.StatusCode = "  login form  ", 0
	if err := RateLimit(&r); err != nil {
		t.Fatal(err)
	}
	if r.Name != "login form" || r.StatusCode != 429 {
		t.Fatalf("got name %q, status %d", r.Name, r.StatusCode)
	}
}

func TestRateLimitBoundaries(t *testing.T) {
	ok := map[string]func(r *store.RateLimit){
		"name 1 char":         func(r *store.RateLimit) { r.Name = "a" },
		"name 64 chars":       func(r *store.RateLimit) { r.Name = strings.Repeat("a", 64) },
		"name symbols":        func(r *store.RateLimit) { r.Name = "9 a_b.c-d" },
		"rps 1":               func(r *store.RateLimit) { r.RequestsPerSecond = 1 },
		"rps 100000":          func(r *store.RateLimit) { r.RequestsPerSecond = 100000 },
		"burst 0":             func(r *store.RateLimit) { r.Burst = 0 },
		"burst 100000":        func(r *store.RateLimit) { r.Burst = 100000 },
		"max_connections 0":   func(r *store.RateLimit) { r.MaxConnections = 0 },
		"max_connections 1e5": func(r *store.RateLimit) { r.MaxConnections = 100000 },
		"status 503":          func(r *store.RateLimit) { r.StatusCode = 503 },
		"status 403":          func(r *store.RateLimit) { r.StatusCode = 403 },
	}
	for name, mut := range ok {
		r := validRateLimit()
		mut(&r)
		if err := RateLimit(&r); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRateLimitRejects(t *testing.T) {
	bad := []struct {
		field string
		mut   func(r *store.RateLimit)
	}{
		{"name", func(r *store.RateLimit) { r.Name = "" }},
		{"name", func(r *store.RateLimit) { r.Name = "   " }},
		{"name", func(r *store.RateLimit) { r.Name = strings.Repeat("a", 65) }},
		{"name", func(r *store.RateLimit) { r.Name = "-api" }},
		{"name", func(r *store.RateLimit) { r.Name = "api/v1" }},
		{"requests_per_second", func(r *store.RateLimit) { r.RequestsPerSecond = 0 }},
		{"requests_per_second", func(r *store.RateLimit) { r.RequestsPerSecond = 100001 }},
		{"burst", func(r *store.RateLimit) { r.Burst = -1 }},
		{"burst", func(r *store.RateLimit) { r.Burst = 100001 }},
		{"max_connections", func(r *store.RateLimit) { r.MaxConnections = -1 }},
		{"max_connections", func(r *store.RateLimit) { r.MaxConnections = 100001 }},
		{"status_code", func(r *store.RateLimit) { r.StatusCode = 418 }},
		{"status_code", func(r *store.RateLimit) { r.StatusCode = 200 }},
	}
	for _, c := range bad {
		r := validRateLimit()
		c.mut(&r)
		err := RateLimit(&r)
		if fe, ok := err.(Errors); !ok || len(fe) != 1 || fe[0].Field != c.field {
			t.Errorf("%s: expected one error for the field, got %v", c.field, err)
		}
	}
}

func TestRateLimitReportsEveryField(t *testing.T) {
	r := store.RateLimit{Name: "", RequestsPerSecond: 0, Burst: -1, MaxConnections: -1, StatusCode: 418}
	fe, ok := RateLimit(&r).(Errors)
	if !ok {
		t.Fatalf("expected Errors, got %T", RateLimit(&r))
	}
	got := map[string]bool{}
	for _, f := range fe {
		got[f.Field] = true
	}
	for _, f := range []string{"name", "requests_per_second", "burst", "max_connections", "status_code"} {
		if !got[f] {
			t.Errorf("no error for %s in %v", f, fe)
		}
	}
}

func TestRealIPHeader(t *testing.T) {
	for _, h := range []string{"X-Forwarded-For", "X-Real-IP", "CF-Connecting-IP", "True-Client-IP"} {
		if !RealIPHeader(h) {
			t.Errorf("%s: rejected", h)
		}
	}
	for _, h := range []string{"", "x-forwarded-for", "X-Forwarded-For ", "Forwarded", "X-Client-IP"} {
		if RealIPHeader(h) {
			t.Errorf("%q: accepted", h)
		}
	}
}

// Per-minute rates, burst modes and path policies.
func TestRateLimitOptions(t *testing.T) {
	r := &store.RateLimit{Name: "login", RequestsPerSecond: 10, RequestsPerMinute: 30, Burst: 5, BurstMode: "delay", BurstDelay: 2}
	if err := RateLimit(r); err != nil || r.RequestsPerSecond != 0 || r.Rate() != "30r/m" || r.BurstArgs() != " burst=5 delay=2" {
		t.Fatalf("per minute: %v %+v", err, r)
	}
	r = &store.RateLimit{Name: "x", RequestsPerSecond: 10, Burst: 5, BurstDelay: 3}
	if err := RateLimit(r); err != nil || r.BurstMode != store.BurstNoDelay || r.BurstDelay != 0 || r.BurstArgs() != " burst=5 nodelay" || r.Rate() != "10r/s" {
		t.Fatalf("defaults as before: %v %+v", err, r)
	}
	r = &store.RateLimit{Name: "x", RequestsPerSecond: 10, Burst: 5, BurstMode: "delay"}
	if err := RateLimit(r); err != nil || r.BurstArgs() != " burst=5" {
		t.Fatalf("delay all: %v %q", err, r.BurstArgs())
	}
	for name, r := range map[string]*store.RateLimit{
		"mode":          {Name: "x", RequestsPerSecond: 1, BurstMode: "later"},
		"delay > burst": {Name: "x", RequestsPerSecond: 1, Burst: 2, BurstMode: "delay", BurstDelay: 3},
		"rpm range":     {Name: "x", RequestsPerMinute: MaxRequestsPerMinute + 1},
		"no rate":       {Name: "x"},
	} {
		if err := RateLimit(r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	h := &store.ProxyHost{Domains: []string{"a.example.com"}, ForwardHost: "app", ForwardPort: 80, RateLimitPaths: []store.RateLimitPath{
		{Path: " /login/ ", RateLimitID: 1}, {Path: "/api", RateLimitID: 2}}}
	if err := ProxyHost(h); err != nil || h.RateLimitPaths[0].Path != "/login" {
		t.Fatalf("paths: %v %+v", err, h.RateLimitPaths)
	}
	for _, bad := range []store.RateLimitPath{{Path: "/", RateLimitID: 1}, {Path: "login", RateLimitID: 1}, {Path: "/a/../b", RateLimitID: 1},
		{Path: "/__corvus/x", RateLimitID: 1}, {Path: "/a b", RateLimitID: 1}, {Path: "/ok", RateLimitID: 0}} {
		h := &store.ProxyHost{Domains: []string{"a.example.com"}, ForwardHost: "app", ForwardPort: 80, RateLimitPaths: []store.RateLimitPath{bad}}
		if err := ProxyHost(h); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	h = &store.ProxyHost{Domains: []string{"a.example.com"}, ForwardHost: "app", ForwardPort: 80, RateLimitPaths: []store.RateLimitPath{
		{Path: "/Login", RateLimitID: 1}, {Path: "/login", RateLimitID: 2}}}
	if err := ProxyHost(h); err == nil {
		t.Error("duplicate path accepted")
	}
	a := &store.RateLimit{Name: "a", StatusCode: 429}
	if RateLimitsCompatible([]*store.RateLimit{a, {Name: "b", StatusCode: 429}}) != nil ||
		RateLimitsCompatible([]*store.RateLimit{a, {Name: "b", StatusCode: 503}}) == nil ||
		RateLimitsCompatible([]*store.RateLimit{a, {Name: "b", StatusCode: 429, DryRun: true}}) == nil {
		t.Error("compatibility")
	}
}
