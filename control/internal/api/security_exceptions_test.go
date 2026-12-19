package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

func excBody(name string, skips []string, extra map[string]any) map[string]any {
	b := map[string]any{"name": name, "reason": "the search box sends SQL words", "scope": "all",
		"match": map[string]any{"groups": [][]map[string]any{{{"field": "http.path_normalized", "operator": "under", "value": []string{"/search"}}}}},
		"skips": skips, "confirm": []string{"all_hosts"}}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func TestSecurityExceptionsAPI(t *testing.T) {
	e := newFullEnv(t)
	viewer := e.as("viewer")
	op := e.as("operator")
	ph := e.must(201, "POST", "/api/proxy-hosts", map[string]any{"domains": []string{"x.example.com"}, "forward_scheme": "http", "forward_host": "app", "forward_port": 8080})
	hostID := id(objOf(t, ph, "proxy_host"))

	// validation: fields, skips, reason, confirmations
	for _, c := range []struct {
		body        map[string]any
		field, code string
	}{
		{excBody("x", []string{"exploits:sqli"}, map[string]any{"reason": ""}), "reason", "required"},
		{excBody("x", []string{"body:regex-error"}, nil), "skips[0]", "not_skippable"},
		{excBody("x", []string{"det:x"}, nil), "skips[0]", "reserved"},
		{excBody("x", []string{"challenge"}, map[string]any{"match": map[string]any{"groups": [][]map[string]any{{{"field": "http.body", "operator": "contains", "value": []string{"x"}}}}}}), "match.groups.0.0", "not_allowed"},
		{excBody("x", []string{"challenge"}, map[string]any{"confirm": []string{}}), "confirm", "confirm_required"},
		{excBody("x", []string{"waitroom"}, nil), "confirm", "confirm_required"},
		{excBody("x", []string{"challenge"}, map[string]any{"origin": map[string]any{"nope": 1}}), "origin", "invalid"},
		{excBody("x", []string{"challenge"}, map[string]any{"expires_at": time.Now().Add(-time.Hour)}), "expires_at", "invalid"},
	} {
		m := e.must(422, "POST", "/api/security-exceptions", c.body)
		if f := zsFirst(m); f.field != c.field || f.code != c.code {
			t.Errorf("%v: %+v, want %s %s", c.body["skips"], f, c.field, c.code)
		}
	}
	if w, _ := e.zsAs(viewer, "POST", "/api/security-exceptions", excBody("v", []string{"challenge"}, nil)); w.Code != 403 {
		t.Fatalf("viewer create: %d", w.Code)
	}

	exp := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	w, m := e.zsAs(op, "POST", "/api/security-exceptions", excBody("search", []string{"exploits:sqli", "autoban"}, map[string]any{"expires_at": exp}))
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	x := objOf(t, m, "exception")
	xid := id(x)
	uid, _ := x["uid"].(string)
	if x["enabled"] != true || !strings.HasPrefix(uid, "exc_") || m["version"] == nil || x["expired"] != false || x["orphaned"] != false {
		t.Fatalf("created: %v", x)
	}
	if ws := x["warnings"].([]any); len(ws) != 1 || ws[0] != "all_hosts" {
		t.Fatalf("warnings: %v", x["warnings"])
	}
	sent := x["sentence"].(map[string]any)
	if sent["key"] != "exceptions.sentence.all" || sent["args"].(map[string]any)["skips"].([]any)[0] != "exploits:sqli" {
		t.Fatalf("sentence: %v", sent)
	}
	origin, _ := json.Marshal(x["origin"])
	if string(origin) != `{"kind":"manual"}` || x["created_by"] == nil {
		t.Fatalf("origin %s created_by %v", origin, x["created_by"])
	}
	// the compiled configuration carries it
	rules := readDeployed(t, e)
	if !strings.Contains(rules, `"exceptions":[{"id":`) || !strings.Contains(rules, `"exploits:sqli"`) {
		t.Fatalf("rules.json: %s", rules)
	}

	list := e.getList("/api/security-exceptions", viewer)
	if len(list) != 1 || list[0]["name"] != "search" {
		t.Fatalf("list: %v", list)
	}
	if w, g := e.do("GET", "/api/security-exceptions/"+itoa(xid), nil, withCookie(viewer)); w.Code != 200 || g["uid"] != uid {
		t.Fatalf("get: %d %v", w.Code, g)
	}
	if w, _ := e.do("GET", "/api/security-exceptions/9999", nil, withCookie(viewer)); w.Code != 404 {
		t.Fatalf("get missing: %d", w.Code)
	}

	// update: host scope, a header condition needs its confirmation; the old expiry stays
	upd := excBody("search 2", []string{"exploits:sqli"}, map[string]any{"scope": "hosts", "host_ids": []int64{hostID},
		"match":   map[string]any{"groups": [][]map[string]any{{{"field": "http.header", "name": "X-Token", "operator": "exists"}}}},
		"confirm": []string{}, "expires_at": exp})
	m = e.must(422, "PUT", "/api/security-exceptions/"+itoa(xid), upd)
	if f := zsFirst(m); f.code != "confirm_required" {
		t.Fatalf("header condition: %+v", f)
	}
	upd["confirm"] = []string{"client_controlled"}
	x = objOf(t, e.must(200, "PUT", "/api/security-exceptions/"+itoa(xid), upd), "exception")
	if x["scope"] != "hosts" || x["name"] != "search 2" || x["uid"] != uid {
		t.Fatalf("updated: %v", x)
	}

	// switch off and on (turning on checks again)
	e.must(422, "PATCH", "/api/security-exceptions/"+itoa(xid), map[string]any{})
	x = objOf(t, e.must(200, "PATCH", "/api/security-exceptions/"+itoa(xid), map[string]any{"enabled": false}), "exception")
	if x["enabled"] != false {
		t.Fatalf("disabled: %v", x)
	}
	e.must(422, "PATCH", "/api/security-exceptions/"+itoa(xid), map[string]any{"enabled": true})
	x = objOf(t, e.must(200, "PATCH", "/api/security-exceptions/"+itoa(xid), map[string]any{"enabled": true, "confirm": []string{"client_controlled"}}), "exception")
	if x["enabled"] != true {
		t.Fatalf("enabled: %v", x)
	}

	// deleting the only host leaves it orphaned
	e.must(200, "DELETE", "/api/proxy-hosts/"+itoa(hostID), nil)
	if g := e.getList("/api/security-exceptions", viewer); g[0]["orphaned"] != true {
		t.Fatalf("orphaned: %v", g[0])
	}
	if rules := readDeployed(t, e); strings.Contains(rules, `"exceptions":[{`) {
		t.Fatalf("an orphaned exception is not rendered: %s", rules)
	}
	e.must(200, "DELETE", "/api/security-exceptions/"+itoa(xid), nil)
	e.must(404, "DELETE", "/api/security-exceptions/"+itoa(xid), nil)

	acts := strings.Join(auditActions(t, e.testEnv), " ")
	for _, a := range []string{"exception.create", "exception.update", "exception.disable", "exception.enable", "exception.delete"} {
		if !strings.Contains(acts, a) {
			t.Errorf("audit: no %s in %s", a, acts)
		}
	}
	list2, _ := e.s.Store.ListAudit(context.Background(), 100)
	for _, a := range list2 {
		if a.Action == "exception.update" && (a.Target != "exception:"+uid || !strings.Contains(string(a.Detail), `"reason"`)) {
			t.Errorf("audit entry: %+v", a)
		}
	}
}

// At most MaxExceptionsPerHost exceptions apply to one host (exceptions for all hosts
// count for each), and MaxExceptions in all.
func TestSecurityExceptionLimits(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	h := &store.ProxyHost{Domains: []string{"l.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true}
	if err := e.s.Store.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	mk := func(scope string, hosts []int64) *store.SecurityException {
		return &store.SecurityException{Name: "x", Reason: "r", Enabled: true, Scope: scope, HostIDs: hosts, Skips: []string{"challenge"},
			Match: store.Expression{Groups: [][]store.Condition{{{Field: "http.method", Operator: "in", Value: []string{"GET"}}}}}}
	}
	for i := 0; i < validate.MaxExceptionsPerHost-1; i++ {
		if err := e.s.Store.SaveSecurityException(ctx, mk("hosts", []int64{h.ID})); err != nil {
			t.Fatal(err)
		}
	}
	body := excBody("one more", []string{"autoban"}, map[string]any{"scope": "hosts", "host_ids": []int64{h.ID}})
	e.must(201, "POST", "/api/security-exceptions", body)
	m := e.must(409, "POST", "/api/security-exceptions", body)
	if !strings.Contains(m["message"].(string), "one proxy host") {
		t.Fatalf("per host: %v", m)
	}
	m = e.must(409, "POST", "/api/security-exceptions", excBody("all", []string{"autoban"}, nil))
	if !strings.Contains(m["message"].(string), "one proxy host") {
		t.Fatalf("scope all counts for every host: %v", m)
	}
	for i := validate.MaxExceptionsPerHost; i < validate.MaxExceptions; i++ {
		if err := e.s.Store.SaveSecurityException(ctx, mk("hosts", []int64{})); err != nil {
			t.Fatal(err)
		}
	}
	h2 := &store.ProxyHost{Domains: []string{"l2.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true}
	if err := e.s.Store.SaveProxyHost(ctx, h2); err != nil {
		t.Fatal(err)
	}
	m = e.must(409, "POST", "/api/security-exceptions", excBody("x", []string{"autoban"}, map[string]any{"scope": "hosts", "host_ids": []int64{h2.ID}}))
	if !strings.Contains(m["message"].(string), "at most 500") {
		t.Fatalf("instance limit: %v", m)
	}
}

// An expired exception triggers one redeploy, so it leaves the configuration.
func TestRedeployExpiredException(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	start := time.Now()
	exp := start.Add(time.Minute)
	x := &store.SecurityException{Name: "x", Reason: "r", Enabled: true, Scope: "all", Skips: []string{"challenge"}, ExpiresAt: &exp,
		Match: store.Expression{Groups: [][]store.Condition{{{Field: "http.method", Operator: "in", Value: []string{"GET"}}}}}}
	if err := e.s.Store.SaveSecurityException(ctx, x); err != nil {
		t.Fatal(err)
	}
	if got := e.s.redeployExpired(ctx, start, start.Add(30*time.Second)); !got.Equal(start) {
		t.Fatalf("not expired yet: %v", got)
	}
	before := e.runner.reloads
	later := start.Add(2 * time.Minute)
	if got := e.s.redeployExpired(ctx, start, later); !got.Equal(later) || e.runner.reloads != before+1 {
		t.Fatalf("expired: next %v, reloads %d → %d", got, before, e.runner.reloads)
	}
	if got := e.s.redeployExpired(ctx, later, later.Add(time.Minute)); !got.Equal(later) || e.runner.reloads != before+1 {
		t.Fatal("redeployed twice")
	}
	ctx2, cancel := context.WithCancel(ctx)
	cancel()
	e.s.ExceptionExpiryLoop(ctx2) // returns at once
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// readDeployed returns the rules.json of the active configuration.
func readDeployed(t *testing.T, e *fullEnv) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, "nginx", "current", "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// An IP list used by a security exception keeps its kind, as one used by a security rule:
// also when no deployment renders the exception yet (no hosts), and the lists page
// counts the exceptions that use it.
func TestIPListKindUsedByException(t *testing.T) {
	e := newFullEnv(t)
	l := objOf(t, e.must(201, "POST", "/api/ip-lists", map[string]any{"name": "hooks", "items": []string{"192.0.2.0/24"}}), "ip_list")
	lid := id(l)
	body := excBody("hooks", []string{"autoban"}, map[string]any{
		"match": map[string]any{"groups": [][]map[string]any{{{"field": "ip.src", "operator": "in", "value": []string{"list:" + itoa(lid)}}}}}})
	e.must(201, "POST", "/api/security-exceptions", body)
	m := e.must(422, "PUT", "/api/ip-lists/"+itoa(lid), map[string]any{"name": "hooks", "kind": "user_agent", "items": []string{"AhrefsBot"}})
	if f := zsFirst(m); f.field != "kind" || f.code != "in_use" {
		t.Fatalf("kind change: %+v", f)
	}
	for _, g := range e.getList("/api/ip-lists", e.cookie) {
		if id(g) == lid && (g["exceptions"] != float64(1) || g["rules"] != float64(0)) {
			t.Fatalf("usage: %v", g)
		}
	}
	// the list still deploys with the exception
	e.must(201, "POST", "/api/proxy-hosts", map[string]any{"domains": []string{"x.example.com"}, "forward_scheme": "http", "forward_host": "app", "forward_port": 8080})
	// items of the same kind may change
	e.must(200, "PUT", "/api/ip-lists/"+itoa(lid), map[string]any{"name": "hooks", "items": []string{"198.51.100.0/24"}})
}
