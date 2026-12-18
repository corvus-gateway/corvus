package api

import "testing"

// Rate limit policies per minute with a delayed burst, and path policies on a host;
// policies that cannot share a host (status code, observe mode) are refused.
func TestRateLimitPathsAPI(t *testing.T) {
	t.Parallel()
	e := newFullEnv(t)
	var m map[string]any
	mk := func(name string, extra map[string]any) int64 {
		body := map[string]any{"name": name, "requests_per_second": 10, "burst": 5}
		for k, v := range extra {
			body[k] = v
		}
		m = objOf(e.t, e.must(201, "POST", "/api/rate-limits", body), "rate_limit")
		return id(m)
	}
	site := mk("site", nil)
	other := mk("other", map[string]any{"status_code": 503})
	login := mk("login", map[string]any{"requests_per_minute": 5, "burst_mode": "delay", "burst_delay": 2})
	if m["requests_per_minute"] != float64(5) || m["requests_per_second"] != float64(0) || m["burst_mode"] != "delay" || m["burst_delay"] != float64(2) {
		t.Fatalf("policy: %v", m)
	}
	h := e.zzhCreateHost(zzhWith(zzhHost("a.example.com"), "rate_limit_id", site,
		"rate_limit_paths", []map[string]any{{"path": "/login/", "rate_limit_id": login}}))
	got := e.must(200, "GET", "/api/proxy-hosts/"+itoa(h), nil)
	paths, _ := got["rate_limit_paths"].([]any)
	if len(paths) != 1 || paths[0].(map[string]any)["path"] != "/login" {
		t.Fatalf("paths: %v", got["rate_limit_paths"])
	}
	// omitted: unchanged
	e.must(200, "PUT", "/api/proxy-hosts/"+itoa(h), zzhWith(zzhHost("a.example.com"), "rate_limit_id", site))
	if got := e.must(200, "GET", "/api/proxy-hosts/"+itoa(h), nil); len(got["rate_limit_paths"].([]any)) != 1 {
		t.Fatalf("paths dropped: %v", got["rate_limit_paths"])
	}
	bad := e.must(422, "PUT", "/api/proxy-hosts/"+itoa(h), zzhWith(zzhHost("a.example.com"), "rate_limit_id", site,
		"rate_limit_paths", []map[string]any{{"path": "/search", "rate_limit_id": other}}))
	zzhHasField(t, bad, "rate_limit_paths[0].rate_limit_id", "incompatible")
	bad = e.must(422, "PUT", "/api/proxy-hosts/"+itoa(h), zzhWith(zzhHost("a.example.com"),
		"rate_limit_paths", []map[string]any{{"path": "/", "rate_limit_id": login}}))
	zzhHasField(t, bad, "rate_limit_paths[0].path", "invalid")
	bad = e.must(422, "PUT", "/api/proxy-hosts/"+itoa(h), zzhWith(zzhHost("a.example.com"),
		"rate_limit_paths", []map[string]any{{"path": "/x", "rate_limit_id": 999}}))
	zzhHasField(t, bad, "rate_limit_paths[0].rate_limit_id", "not_found")
	// a policy used only for a path cannot be deleted
	e.must(409, "DELETE", "/api/rate-limits/"+itoa(login), nil)
	// changing a policy so it no longer matches the policies it shares a host with is
	// refused with a field error (not a failed render); a disabled one limits nothing
	bad = e.must(422, "PUT", "/api/rate-limits/"+itoa(login), map[string]any{"name": "login", "requests_per_minute": 5, "status_code": 503})
	zzhHasField(t, bad, "status_code", "incompatible")
	bad = e.must(422, "PUT", "/api/rate-limits/"+itoa(site), map[string]any{"name": "site", "requests_per_second": 10, "dry_run": true})
	zzhHasField(t, bad, "status_code", "incompatible")
	e.must(200, "PUT", "/api/rate-limits/"+itoa(login), map[string]any{"name": "login", "requests_per_minute": 5, "status_code": 503, "enabled": false})
	bad = e.must(422, "PUT", "/api/rate-limits/"+itoa(login), map[string]any{"name": "login", "requests_per_minute": 5, "status_code": 503, "enabled": true})
	zzhHasField(t, bad, "status_code", "incompatible")
	e.must(200, "PUT", "/api/rate-limits/"+itoa(other), map[string]any{"name": "other", "requests_per_second": 1, "status_code": 503, "dry_run": true})
}
