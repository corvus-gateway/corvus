package api

import (
	"context"
	"testing"

	"corvus/control/internal/store"
)

// GET /api/bots lists the compiled-in catalogue, the snapshot's age and whether the
// gateway's resolver can serve the reverse DNS check; PUT /api/settings/bots is for
// admins, deployed and audited.
func TestBotsAPI(t *testing.T) {
	e := newFullEnv(t)
	m := e.must(200, "GET", "/api/bots", nil)
	list, _ := m["bots"].([]any)
	if len(list) < 6 || m["generated"] == nil || m["max_age_days"].(float64) != 30 || m["resolver_usable"] != true || m["resolver"] != "127.0.0.11" {
		t.Fatalf("GET /api/bots: %v", m)
	}
	g := list[0].(map[string]any)
	if g["id"] != "googlebot" || g["networks_v4"].(float64) == 0 || g["networks_v6"].(float64) == 0 {
		t.Fatalf("googlebot: %v", g)
	}
	if s := objOf(t, m, "settings"); s["reverse_dns"] != false {
		t.Fatalf("reverse DNS must be off by default: %v", s)
	}
	viewer := e.as("viewer")
	if w, _ := e.do("GET", "/api/bots", nil, withCookie(viewer)); w.Code != 200 {
		t.Fatalf("viewer GET: %d", w.Code)
	}
	operator := e.as("operator")
	if w, _ := e.do("PUT", "/api/settings/bots", map[string]any{"reverse_dns": true}, withCookie(operator), withCSRF()); w.Code != 403 {
		t.Fatalf("operator PUT: %d, want 403", w.Code)
	}
	if code, _ := e.call("PUT", "/api/settings/bots", map[string]any{"reverse_dns": "yes"}); code != 400 {
		t.Fatalf("invalid body: %d", code)
	}
	if code, _ := e.call("PUT", "/api/settings/bots", map[string]any{"reverse_dns": true, "other": 1}); code != 400 {
		t.Fatalf("unknown field: %d", code)
	}
	before := auditCount(t, e.s, "bots.update")
	out := e.must(200, "PUT", "/api/settings/bots", map[string]any{"reverse_dns": true})
	if out["version"] == nil || objOf(t, objOf(t, out, "bots"), "settings")["reverse_dns"] != true {
		t.Fatalf("PUT: %v", out)
	}
	if got, _ := e.s.Store.BotSettings(context.Background()); !got.ReverseDNS {
		t.Fatal("not stored")
	}
	if auditCount(t, e.s, "bots.update") != before+1 {
		t.Fatal("not audited")
	}
	// a resolver given by name cannot serve the check
	e.s.Paths.Resolver = "dns.example"
	if m := e.must(200, "GET", "/api/bots", nil); m["resolver_usable"] != false {
		t.Fatalf("resolver by name: %v", m["resolver_usable"])
	}
}

// The host fields: verified_bots (under_attack_config, nil = on) and fake_bots (off by
// default, validated).
func TestProxyHostBotFields(t *testing.T) {
	e := newFullEnv(t)
	host := func(extra map[string]any) map[string]any {
		m := map[string]any{"domains": []string{"bots.example.com"}, "forward_host": "app", "forward_port": 80}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	created := objOf(t, e.must(201, "POST", "/api/proxy-hosts", host(nil)), "proxy_host")
	id := itoa(int64(created["id"].(float64)))
	if created["fake_bots"] != "off" || objOf(t, created, "under_attack_config")["verified_bots"] != true {
		t.Fatalf("defaults: %v %v", created["fake_bots"], created["under_attack_config"])
	}
	upd := objOf(t, e.must(200, "PUT", "/api/proxy-hosts/"+id, host(map[string]any{"fake_bots": "block",
		"under_attack": "on", "under_attack_config": map[string]any{"verified_bots": false}})), "proxy_host")
	if upd["fake_bots"] != "block" || objOf(t, upd, "under_attack_config")["verified_bots"] != false {
		t.Fatalf("update: %v %v", upd["fake_bots"], upd["under_attack_config"])
	}
	// omitted: unchanged
	upd = objOf(t, e.must(200, "PUT", "/api/proxy-hosts/"+id, host(map[string]any{"notes": "x"})), "proxy_host")
	if upd["fake_bots"] != "block" || objOf(t, upd, "under_attack_config")["verified_bots"] != false {
		t.Fatalf("update without the fields: %v %v", upd["fake_bots"], upd["under_attack_config"])
	}
	code, m := e.call("PUT", "/api/proxy-hosts/"+id, host(map[string]any{"fake_bots": "ban"}))
	if code != 422 || len(fieldErrsOf(m)) != 1 || fieldErrsOf(m)[0] != (fieldErr{"fake_bots", "invalid"}) {
		t.Fatalf("invalid fake_bots: %d %v", code, m)
	}
}

// A host stored before the setting existed (no verified_bots in its under-attack
// settings) reads as it behaves: verified bots are let through.
func TestProxyHostBotDefaultsOnRead(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	h := &store.ProxyHost{Domains: []string{"old.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80,
		Enabled: true, UnderAttack: "on", UnderAttackConfig: store.UnderAttackConfig{Mode: "js"}}
	if err := e.s.Store.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.s.Store.ProxyHostByID(ctx, h.ID); st.UnderAttackConfig.VerifiedBots != nil {
		t.Fatal("test setup: the stored host must have no verified_bots")
	}
	one := e.must(200, "GET", "/api/proxy-hosts/"+itoa(h.ID), nil)
	if objOf(t, one, "under_attack_config")["verified_bots"] != true || one["fake_bots"] != "off" {
		t.Fatalf("GET: %v %v", one["under_attack_config"], one["fake_bots"])
	}
	code, list := e.callList("GET", "/api/proxy-hosts")
	if code != 200 || len(list) != 1 || objOf(t, list[0].(map[string]any), "under_attack_config")["verified_bots"] != true {
		t.Fatalf("list: %v", list)
	}
}
