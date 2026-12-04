package autoban

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
	"corvus/control/internal/traffic"
)

func TestNormalizeScanExclude(t *testing.T) {
	got, err := normalizeScanExclude([]string{" App.Example.com/api/auth/ ", "", "app.example.com/api/auth/", "https://shop.example.com", "*.example.org/", "app.example.com/Login"})
	want := []string{"app.example.com/api/auth/", "shop.example.com", "*.example.org", "app.example.com/Login"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized %v %v, want %v", got, err, want)
	}
	if got, err := normalizeScanExclude(nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("nil → empty list: %v %v", got, err)
	}
	long := "/" + strings.Repeat("a", maxScanExcludePath)
	for _, bad := range []string{"not a domain", "/api", "app.example.com/a b", "app.example.com/a?x=1", "app.example.com/a#x", "app.example.com" + long, "exa_mple.com",
		"app.example.com/api%2Fauth", "app.example.com/caf%C3%A9", "app.example.com/50%"} { // logged paths are decoded
		if _, err := normalizeScanExclude([]string{bad}); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
	many := make([]string, MaxScanExclude+1)
	for i := range many {
		many[i] = "h.example.com/p" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	if _, err := normalizeScanExclude(many); err == nil {
		t.Error("too many entries accepted")
	}
}

func TestValidateScanExclude(t *testing.T) {
	s := DefaultSettings()
	s.ScanExclude = []string{"bad host"}
	if err := Validate(&s); err == nil {
		t.Fatal("invalid entry accepted")
	}
	s.ScanExclude = nil
	if err := Validate(&s); err != nil || s.ScanExclude == nil {
		t.Fatalf("nil list: %v %v", s.ScanExclude, err)
	}
}

func TestScanMatcher(t *testing.T) {
	if scanMatcher(nil, hostNames{}) != nil {
		t.Fatal("no entries → nil (count everything)")
	}
	m := scanMatcher([]string{"api.example.com/v1/token", "www.example.com", "static.example.net"},
		loggedNames([]store.ProxyHost{{Domains: []string{"app.example.com", "api.example.com"}}, {Domains: []string{"example.com", "www.example.com"}}, {}}))
	cases := []struct {
		host, path string
		want       bool
	}{
		{"app.example.com", "/v1/token", true}, // logged under the host's first domain
		{"app.example.com", "/v1/token/refresh", true},
		{"app.example.com", "/v1/other", false},
		{"app.example.com", "/", false},
		{"example.com", "/anything", true}, // whole host, named by its second domain
		{"Example.com", "/anything", true},
		{"static.example.net", "/x", true}, // not a proxy host's domain: matched as written
		{"other.example.com", "/v1/token", false},
	}
	for _, c := range cases {
		if got := m(c.host, c.path); got != c.want {
			t.Errorf("%s%s: %v, want %v", c.host, c.path, got, c.want)
		}
	}
}

// Subdomains covered by a host's wildcard domain are logged under that host's first
// domain; the host is picked as nginx picks a server name (exact name, then the longest
// matching wildcard, at any depth).
func TestScanMatcherWildcard(t *testing.T) {
	names := loggedNames([]store.ProxyHost{
		{Domains: []string{"*.example.org"}},
		{Domains: []string{"portal.example.org", "*.apps.example.org"}},
		{Domains: []string{"exact.example.org"}},
	})
	for d, want := range map[string]string{
		"api.example.org":      "*.example.org",
		"a.b.example.org":      "*.example.org", // nginx's leading wildcard spans several labels
		"web.apps.example.org": "portal.example.org",
		"x.y.apps.example.org": "portal.example.org",
		"exact.example.org":    "exact.example.org", // an exact name wins over a wildcard
		"*.apps.example.org":   "portal.example.org",
		"example.org":          "example.org", // "*.example.org" does not cover the bare domain
		"api.example.net":      "api.example.net",
		"notexample.org":       "notexample.org",
	} {
		if got := names.logged(d); got != want {
			t.Errorf("%s: logged as %q, want %q", d, got, want)
		}
	}
	m := scanMatcher([]string{"api.example.org/v1/token", "web.apps.example.org"}, names)
	cases := []struct {
		host, path string
		want       bool
	}{
		{"*.example.org", "/v1/token/refresh", true},
		{"*.example.org", "/v2/token", false},
		{"portal.example.org", "/anything", true},
		{"exact.example.org", "/v1/token", false},
	}
	for _, c := range cases {
		if got := m(c.host, c.path); got != c.want {
			t.Errorf("%s%s: %v, want %v", c.host, c.path, got, c.want)
		}
	}
}

// After a restart the stored exclusions are installed before any traffic is counted,
// not only at the first evaluation.
func TestInstallScanExclude(t *testing.T) {
	_, tc, st := setup(t)
	ctx := context.Background()
	if err := st.SaveProxyHost(ctx, &store.ProxyHost{Domains: []string{"*.example.org"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	set := DefaultSettings()
	set.ScanExclude = []string{"api.example.org/v1/token"}
	saveSettings(t, st, set)
	InstallScanExclude(ctx, st, tc)
	now := time.Now()
	for i := 0; i < 10; i++ {
		tc.Add(&traffic.Record{T: float64(now.Unix()), H: "*.example.org", U: "/v1/token", S: 401, IP: "198.51.100.40"})
		tc.Add(&traffic.Record{T: float64(now.Unix()), H: "*.example.org", U: "/admin", S: 404, IP: "198.51.100.41"})
	}
	counts := tc.IPCounts(time.Hour, now)
	if a := counts["198.51.100.40"]; a.Requests != 10 || a.S4xx != 0 {
		t.Fatalf("excluded responses counted: %+v", a)
	}
	if a := counts["198.51.100.41"]; a.S4xx != 10 {
		t.Fatalf("other responses not counted: %+v", a)
	}
	InstallScanExclude(ctx, nil, tc) // no store: a no-op
	InstallScanExclude(ctx, st, nil)
}

// Issue #555: an app retrying an expired token on one path is not banned as a scanner,
// while 4xx elsewhere and security detections on the excluded path still count.
func TestScanExcludeEvaluate(t *testing.T) {
	s, tc, st := setup(t)
	ctx := context.Background()
	if err := st.SaveProxyHost(ctx, &store.ProxyHost{Domains: []string{"app.example.com", "api.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	set := DefaultSettings()
	set.IncludeScans = true
	set.ScanThreshold = 20
	set.ScanExclude = []string{"api.example.com/v1/token"}
	saveSettings(t, st, set)
	now := time.Now()
	if got := s.Evaluate(ctx, now); len(got) != 0 { // installs the exclusions
		t.Fatalf("banned %v", got)
	}
	add := func(ip, path string, status, n int, x string) {
		for i := 0; i < n; i++ {
			tc.Add(&traffic.Record{T: float64(now.Unix() - int64(i)), H: "app.example.com", U: path, S: status, IP: ip, X: x})
		}
	}
	add("198.51.100.20", "/v1/token", 401, 60, "")    // the phone
	add("203.0.113.30", "/v2/token", 401, 30, "")     // another path on the host
	add("203.0.113.31", "/wp-login.php", 404, 30, "") // a scanner elsewhere on the host
	add("203.0.113.32", "/v1/token", 403, 25, "sqli") // attacks on the excluded path still count
	if a := tc.IPCounts(time.Hour, now)["198.51.100.20"]; a.Requests != 60 || a.S4xx != 0 {
		t.Fatalf("excluded responses counted: %+v", a)
	}
	got := map[string]bool{}
	for _, ip := range s.Evaluate(ctx, now) {
		got[ip] = true
	}
	if got["198.51.100.20"] || !got["203.0.113.30"] || !got["203.0.113.31"] || !got["203.0.113.32"] || len(got) != 3 {
		t.Fatalf("banned %v", got)
	}

	// the exclusions apply with automatic bans off too (the "possible scanner" alert)
	set.Enabled = false
	saveSettings(t, st, set)
	s.Evaluate(ctx, now)
	add("198.51.100.22", "/v1/token", 401, 30, "")
	if a := tc.IPCounts(time.Hour, now)["198.51.100.22"]; a.S4xx != 0 {
		t.Fatalf("exclusion not applied with bans off: %+v", a)
	}

	// removing the exclusion counts the path again
	set.Enabled = true
	set.ScanExclude = nil
	saveSettings(t, st, set)
	s.Evaluate(ctx, now)
	add("198.51.100.21", "/v1/token", 401, 30, "")
	if a := tc.IPCounts(time.Hour, now)["198.51.100.21"]; a.S4xx != 30 {
		t.Fatalf("exclusion still applied after removal: %+v", a)
	}
}

func TestLoadScanExcludeDefault(t *testing.T) {
	_, _, st := setup(t)
	ctx := context.Background()
	// settings saved before scan_exclude existed
	if err := st.SetMeta(ctx, "autoban", `{"enabled":true,"threshold":20,"window_s":600,"duration_s":900,"include_scans":true,"scan_threshold":200}`); err != nil {
		t.Fatal(err)
	}
	if set := Load(ctx, st); set.ScanExclude == nil || len(set.ScanExclude) != 0 || !set.IncludeScans {
		t.Fatalf("loaded %+v", set)
	}
}
