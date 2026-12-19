package validate

import (
	"testing"

	"corvus/control/internal/store"
)

func TestUnderAttackDefaults(t *testing.T) {
	h := validHost()
	if err := ProxyHost(&h); err != nil {
		t.Fatal(err)
	}
	c := h.UnderAttackConfig
	if h.UnderAttack != "off" || c.Mode != "js" || c.Difficulty != 16 || c.TTL != 3600 || c.Bind != "ip" ||
		c.RPS != 200 || c.BlockedPct == nil || *c.BlockedPct != 50 || c.WindowS != 30 || c.DurationS != 900 {
		t.Fatalf("defaults: %q %+v", h.UnderAttack, c)
	}
	// an explicit 0 % disables the ratio trigger and is kept
	h = validHost()
	zero := 0.0
	h.UnderAttack, h.UnderAttackConfig.BlockedPct = "auto", &zero
	if err := ProxyHost(&h); err != nil || *h.UnderAttackConfig.BlockedPct != 0 {
		t.Fatalf("blocked_pct 0: %v %v", *h.UnderAttackConfig.BlockedPct, err)
	}
}

func TestUnderAttackModes(t *testing.T) {
	for _, v := range []string{"off", "on", "auto"} {
		h := validHost()
		h.UnderAttack = v
		if err := ProxyHost(&h); err != nil || h.UnderAttack != v {
			t.Errorf("%s: %q %v", v, h.UnderAttack, err)
		}
	}
	pct := func(v float64) *float64 { return &v }
	bad := map[string]func(h *store.ProxyHost){
		"under_attack":                   func(h *store.ProxyHost) { h.UnderAttack = "ON" },
		"under_attack_config.mode":       func(h *store.ProxyHost) { h.UnderAttackConfig.Mode = "captcha" },
		"under_attack_config.difficulty": func(h *store.ProxyHost) { h.UnderAttackConfig.Difficulty = 30 },
		"under_attack_config.ttl_s":      func(h *store.ProxyHost) { h.UnderAttackConfig.TTL = 60 },
		"under_attack_config.bind":       func(h *store.ProxyHost) { h.UnderAttackConfig.Bind = "ua" },
		"under_attack_config.rps":        func(h *store.ProxyHost) { h.UnderAttackConfig.RPS = -5 },
		"under_attack_config.blocked_pct": func(h *store.ProxyHost) {
			h.UnderAttackConfig.BlockedPct = pct(150)
		},
		"under_attack_config.window_s":   func(h *store.ProxyHost) { h.UnderAttackConfig.WindowS = 5 },
		"under_attack_config.duration_s": func(h *store.ProxyHost) { h.UnderAttackConfig.DurationS = 86401 },
	}
	for field, mut := range bad {
		h := validHost()
		mut(&h)
		err := ProxyHost(&h)
		if fe, ok := err.(Errors); !ok || len(fe) != 1 || fe[0].Field != field {
			t.Errorf("%s: expected one error for the field, got %v", field, err)
		}
	}
}

// The parent domain of the pass cookie must be a parent of every name of the host.
func TestUnderAttackCookieDomain(t *testing.T) {
	ok := map[string][]string{
		" Example.COM ": {"a.example.com", "B.example.com"},
		"example.com":   {"example.com", "*.example.com"},
		"shop.example":  {"x.y.shop.example"},
	}
	for d, names := range ok {
		h := validHost()
		h.Domains, h.UnderAttack, h.UnderAttackConfig.CookieDomain = names, "on", d
		if err := ProxyHost(&h); err != nil {
			t.Errorf("%q for %v: %v", d, names, err)
		}
	}
	h := validHost()
	h.Domains, h.UnderAttackConfig.CookieDomain = []string{"a.example.com"}, " Example.com"
	if err := ProxyHost(&h); err != nil || h.UnderAttackConfig.CookieDomain != "example.com" {
		t.Fatalf("normalised: %q %v", h.UnderAttackConfig.CookieDomain, err)
	}
	bad := map[string][]string{
		"com":             {"a.com"},
		"other.com":       {"a.example.com"},
		"ample.com":       {"a.example.com"},
		"example.com":     {"a.example.com", "a.example.net"},
		"*.example.com":   {"a.example.com"},
		".example.com":    {"a.example.com"},
		"example.com;x=1": {"a.example.com"},
		"a.example.com":   {"example.com"},
	}
	for d, names := range bad {
		h := validHost()
		h.Domains, h.UnderAttackConfig.CookieDomain = names, d
		err := ProxyHost(&h)
		if fe, ok := err.(Errors); !ok || len(fe) != 1 || fe[0].Field != "under_attack_config.cookie_domain" {
			t.Errorf("%q for %v: expected one cookie_domain error, got %v", d, names, err)
		}
	}
}

// Fake-bot handling: off unless chosen; only the four values. Verified bots pass the
// under-attack mode unless turned off (nil = on).
func TestFakeBots(t *testing.T) {
	h := validHost()
	if err := ProxyHost(&h); err != nil || h.FakeBots != store.FakeBotsOff || h.UnderAttackConfig.VerifiedBots == nil || !*h.UnderAttackConfig.VerifiedBots {
		t.Fatalf("defaults: %q %v %v", h.FakeBots, h.UnderAttackConfig.VerifiedBots, err)
	}
	for _, v := range []string{"off", "log", "challenge", "block"} {
		h := validHost()
		h.FakeBots = v
		if err := ProxyHost(&h); err != nil || h.FakeBots != v {
			t.Errorf("%s: %q %v", v, h.FakeBots, err)
		}
	}
	off := false
	h = validHost()
	h.UnderAttackConfig.VerifiedBots = &off
	if err := ProxyHost(&h); err != nil || *h.UnderAttackConfig.VerifiedBots {
		t.Fatalf("verified_bots off not kept: %v", err)
	}
	for _, v := range []string{"Block", "ban", "on"} {
		h := validHost()
		h.FakeBots = v
		err := ProxyHost(&h)
		if fe, ok := err.(Errors); !ok || len(fe) != 1 || fe[0].Field != "fake_bots" {
			t.Errorf("%s: %v", v, err)
		}
	}
}
