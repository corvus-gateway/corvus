package compiler

import (
	"bytes"
	"context"
	"log/slog"
	"net/netip"
	"strings"
	"testing"

	"corvus/control/internal/ipset"
	"corvus/control/internal/store"
)

// rules.json "bots": rendered when a host uses verified bots, with every bot's networks
// as a range file in the list directory; the host settings reach the gateway; reverse
// DNS gets a name server only when the resolver is an IP address.
func TestRulesJSONBots(t *testing.T) {
	c, st := renderPagesEnv(t)
	ctx := context.Background()
	save := func(h *store.ProxyHost) {
		t.Helper()
		h.ForwardScheme, h.ForwardHost, h.ForwardPort, h.Enabled = "http", "app", 80, true
		if err := st.SaveProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	plain := &store.ProxyHost{Domains: []string{"plain.example.com"}}
	save(plain)
	if r := renderRules(t, c, st); r.Bots != nil {
		t.Fatalf("no host uses verified bots, but rules.json has them: %+v", r.Bots)
	}

	// a host stored before the setting existed (under attack on, no verified_bots)
	old := &store.ProxyHost{Domains: []string{"old.example.com"}, UnderAttack: "on"}
	save(old)
	off := false
	noVB := &store.ProxyHost{Domains: []string{"novb.example.com"}, UnderAttack: "auto", UnderAttackConfig: store.UnderAttackConfig{VerifiedBots: &off}}
	save(noVB)
	block := &store.ProxyHost{Domains: []string{"block.example.com"}, FakeBots: store.FakeBotsBlock}
	save(block)
	ch := &store.ProxyHost{Domains: []string{"ch.example.com"}, FakeBots: store.FakeBotsChallenge,
		UnderAttackConfig: store.UnderAttackConfig{Mode: "cookie", TTL: 600, CookieDomain: "example.com"}}
	save(ch)

	r := renderRules(t, c, st)
	host := func(h *store.ProxyHost) hostJSON { return r.Hosts[itoa(h.ID)] }
	if hj := host(old); !hj.VB || hj.Fake != "" || hj.BotCh != nil {
		t.Errorf("old under-attack host: %+v", hj.hostBotJSON)
	}
	if hj := host(noVB); hj.VB {
		t.Errorf("verified bots turned off: %+v", hj.hostBotJSON)
	}
	if hj := host(plain); hj.VB || hj.Fake != "" {
		t.Errorf("plain host: %+v", hj.hostBotJSON)
	}
	if hj := host(block); hj.Fake != "block" || hj.VB || hj.BotCh != nil {
		t.Errorf("fake_bots=block: %+v", hj.hostBotJSON)
	}
	if hj := host(ch); hj.Fake != "challenge" || hj.BotCh == nil || hj.BotCh.Mode != "cookie" || hj.BotCh.TTL != 600 ||
		hj.BotCh.Difficulty != 16 || hj.BotCh.Bind != "ip" || hj.BotCh.CookieDomain != "example.com" || hj.UnderAttack != nil {
		t.Errorf("fake_bots=challenge: %+v %+v", hj.hostBotJSON, hj.BotCh)
	}
	b := r.Bots
	if b == nil || len(b.List) < 6 || b.Generated == 0 || b.MaxAge != 30*86400 || b.RDNS || b.NS != nil {
		t.Fatalf("bots: %+v", b)
	}
	if !strings.Contains(readFile(t, b.List[0].File.Path), "CVIPSET") {
		t.Fatal("not a range file")
	}
	for _, bl := range b.List {
		if bl.ID == "" || len(bl.Tokens) == 0 || !ipset.ValidHash(bl.File.SHA256) || bl.RDNS != nil {
			t.Errorf("%+v", bl)
		}
		if _, err := c.Lists.Check(bl.File.SHA256); err != nil || bl.File.Path != c.Lists.File(bl.File.SHA256) {
			t.Errorf("%s: %s %v", bl.ID, bl.File.Path, err)
		}
	}
	g := b.List[0]
	f, err := c.Lists.Open(g.File.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if ok, _, _ := f.Contains(netip.MustParseAddr("66.249.66.1")); !ok || g.ID != "googlebot" {
		t.Fatal("66.249.66.1 is not in the Googlebot file")
	}

	// reverse DNS: a name server only for an IP resolver
	if err := st.SetBotSettings(ctx, store.BotSettings{ReverseDNS: true}); err != nil {
		t.Fatal(err)
	}
	for resolver, want := range map[string]string{"127.0.0.11": "127.0.0.11:53", "[2001:db8::1]": "[2001:db8::1]:53", "1.1.1.1:5353": "1.1.1.1:5353", "dns.example": ""} {
		c.P.Resolver = resolver
		var logs bytes.Buffer
		prev := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		r := renderRules(t, c, st)
		slog.SetDefault(prev)
		got := ""
		if r.Bots.NS != nil {
			got = netip.AddrPortFrom(netip.MustParseAddr(r.Bots.NS.Host), uint16(r.Bots.NS.Port)).String()
		}
		if got != want || r.Bots.RDNS != (want != "") {
			t.Errorf("%s: ns %q rdns %v", resolver, got, r.Bots.RDNS)
		}
		if want == "" && !strings.Contains(logs.String(), "not an IP address") {
			t.Errorf("%s: no hint logged: %s", resolver, logs.String())
		}
		if want != "" && (len(r.Bots.List[0].RDNS) != 1 || r.Bots.List[0].RDNS[0] != "googlebot.com") {
			t.Errorf("%s: suffixes %v", resolver, r.Bots.List[0].RDNS)
		}
	}
	// a disabled host does not render the bots
	for _, h := range []*store.ProxyHost{old, noVB, block, ch} {
		h.Enabled = false
		if err := st.SaveProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	if r := renderRules(t, c, st); r.Bots != nil {
		t.Fatal("bots rendered for disabled hosts only")
	}
}
