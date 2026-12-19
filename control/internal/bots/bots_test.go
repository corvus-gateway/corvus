package bots

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestCatalogValid(t *testing.T) {
	c, s, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if s == nil || len(c.Bots) < 6 {
		t.Fatalf("catalogue of %d bots", len(c.Bots))
	}
	for _, b := range c.Bots {
		for _, tok := range b.Tokens {
			if tok != strings.ToLower(tok) || len(tok) < MinTokenLen {
				t.Errorf("%s: token %q", b.ID, tok)
			}
		}
		if len(b.Sources) == 0 {
			t.Errorf("%s: no source", b.ID)
		}
		for _, r := range b.RDNS {
			if DeniedSuffix(r) {
				t.Errorf("%s: reverse DNS suffix %q is a cloud customer domain", b.ID, r)
			}
		}
	}
	g := c.Bot("googlebot")
	if g == nil || len(g.RDNS) != 1 || g.RDNS[0] != "googlebot.com" {
		t.Fatalf("googlebot reverse DNS suffixes: %+v", g)
	}
	if c.Bot("nope") != nil {
		t.Fatal("unknown bot found")
	}
}

func TestCatalogRejects(t *testing.T) {
	ok := `{"id":"abot","name":"A","category":"search","tokens":["abot-token"],"sources":[{"url":"https://a.example/x.json","format":"google"}]}`
	cases := map[string]string{
		"version":      `{"version":2,"bots":[` + ok + `]}`,
		"empty":        `{"version":1,"bots":[]}`,
		"unknown key":  `{"version":1,"bots":[` + ok + `],"x":1}`,
		"repeated id":  `{"version":1,"bots":[` + ok + `,` + strings.Replace(ok, "abot-token", "other-token", 1) + `]}`,
		"bad id":       `{"version":1,"bots":[` + strings.Replace(ok, `"abot"`, `"A B"`, 1) + `]}`,
		"no name":      `{"version":1,"bots":[` + strings.Replace(ok, `"A"`, `" "`, 1) + `]}`,
		"category":     `{"version":1,"bots":[` + strings.Replace(ok, "search", "ai", 1) + `]}`,
		"short token":  `{"version":1,"bots":[` + strings.Replace(ok, "abot-token", "bot", 1) + `]}`,
		"upper token":  `{"version":1,"bots":[` + strings.Replace(ok, "abot-token", "ABOT-token", 1) + `]}`,
		"no token":     `{"version":1,"bots":[` + strings.Replace(ok, `["abot-token"]`, `[]`, 1) + `]}`,
		"overlap":      `{"version":1,"bots":[` + ok + `,` + strings.NewReplacer(`"abot"`, `"bbot"`, "abot-token", "xabot-token").Replace(ok) + `]}`,
		"http source":  `{"version":1,"bots":[` + strings.Replace(ok, "https://", "http://", 1) + `]}`,
		"format":       `{"version":1,"bots":[` + strings.Replace(ok, `"google"`, `"csv"`, 1) + `]}`,
		"no source":    `{"version":1,"bots":[` + strings.Replace(ok, `[{"url":"https://a.example/x.json","format":"google"}]`, `[]`, 1) + `]}`,
		"cloud rdns":   `{"version":1,"bots":[` + strings.Replace(ok, `]}`, `],"rdns":["googleusercontent.com"]}`, 1) + `]}`,
		"broad rdns":   `{"version":1,"bots":[` + strings.Replace(ok, `]}`, `],"rdns":["com"]}`, 1) + `]}`,
		"cloud parent": `{"version":1,"bots":[` + strings.Replace(ok, `]}`, `],"rdns":["x.compute.amazonaws.com"]}`, 1) + `]}`,
		"trailing":     `{"version":1,"bots":[` + ok + `]} {}`,
	}
	for name, raw := range cases {
		if _, err := ParseCatalog([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseCatalog([]byte(`{"version":1,"bots":[` + ok + `]}`)); err != nil {
		t.Fatal(err)
	}
}

func TestTokensNoBrowserMatch(t *testing.T) {
	c, _, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	browsers := []string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
		"Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (iPad; CPU OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 [FBAN/FBIOS;FBAV/490.0.0]",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
		"Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/27.0 Chrome/125.0.0.0 Mobile Safari/537.36",
		"Mozilla/5.0 (Linux; Android 14; Pixel 8; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/131.0.6778.81 Mobile Safari/537.36",
		"Mozilla/5.0 (Linux; Android 13; SM-A536B) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36 EdgA/131.0.0.0",
		"Mozilla/5.0 (Android 14; Mobile; rv:133.0) Gecko/133.0 Firefox/133.0",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/115.0.0.0",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 YaBrowser/24.12.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Vivaldi/7.0",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Brave/131",
		"Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile DuckDuckGo/5 Safari/537.36",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 DuckDuckGo/7 Safari/605.1.15",
		"Mozilla/5.0 (Linux; Android 14; K) AppleWebKit/537.36 (KHTML, like Gecko) GSA/15.47.39.29.arm64 Chrome/131.0.0.0 Mobile Safari/537.36",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) GSA/345.0.698346822 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; Xbox; Xbox One) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edge/44.18363.8131",
		"Mozilla/5.0 (SMART-TV; Linux; Tizen 7.0) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/5.0 Chrome/94.0.4606.31 TV Safari/537.36",
		"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (Linux; Android 14; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36 Instagram 358.0.0.0",
		"Mozilla/5.0 (Windows NT 10.0; WOW64; Trident/7.0; rv:11.0) like Gecko",
		"curl/8.5.0",
		"",
	}
	for _, ua := range browsers {
		if id := c.Match(ua); id != "" {
			t.Errorf("browser User-Agent matches %s: %s", id, ua)
		}
	}
	bots := map[string]string{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)": "googlebot",
		"Googlebot-Image/1.0": "googlebot",
		"Mozilla/5.0 (Linux; Android 6.0.1; Nexus 5X Build/MMB29P) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36 (compatible; GoogleBot/2.1; +http://www.google.com/bot.html)": "googlebot",
		"Mozilla/5.0 (compatible; Google-InspectionTool/1.0)": "googlebot",
		"Mozilla/5.0 (compatible; GoogleOther)":               "googlebot",
		"Mozilla/5.0 (X11; Linux x86_64; Storebot-Google/1.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36":                                                "googlebot",
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm) Chrome/131.0.0.0 Safari/537.36":                              "bingbot",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_5) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/13.1.1 Safari/605.1.15 (Applebot/0.1; +http://www.apple.com/go/applebot)": "applebot",
		"DuckDuckBot/1.1; (+http://duckduckgo.com/duckduckbot.html)":                                                                                                                "duckduckbot",
		"Mozilla/5.0+(compatible; UptimeRobot/2.0; http://www.uptimerobot.com/)":                                                                                                    "uptimerobot",
		"Pingdom.com_bot_version_1.4_(http://www.pingdom.com/)":                                                                                                                     "pingdom",
	}
	for ua, want := range bots {
		if got := c.Match(ua); got != want {
			t.Errorf("%q: got %q, want %q", ua, got, want)
		}
	}
}

func TestSnapshot(t *testing.T) {
	c, s, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(rangesJSON) > MaxSnapshotBytes {
		t.Fatalf("ranges.json has %d bytes", len(rangesJSON))
	}
	if s.Generated.IsZero() || s.Generated.After(time.Now().Add(time.Hour)) {
		t.Fatalf("generated %v", s.Generated)
	}
	for _, b := range c.Bots {
		sb := s.Bots[b.ID]
		n := len(sb.V4) + len(sb.V6)
		if n == 0 || n > MaxPrefixesPerBot || len(sb.Sources) != len(b.Sources) {
			t.Errorf("%s: %d networks, %d sources", b.ID, n, len(sb.Sources))
		}
		set, err := sb.Set()
		if err != nil || set.Ranges() == 0 {
			t.Errorf("%s: set %v", b.ID, err)
		}
		for _, v := range append(append([]string{}, sb.V4...), sb.V6...) {
			if err := CheckPrefix(netip.MustParsePrefix(v)); err != nil {
				t.Error(err)
			}
		}
	}
	// the integration test's addresses: a Googlebot address and one that is nobody's
	set, _ := s.Bots["googlebot"].Set()
	if ok, _ := set.Contains(netip.MustParseAddr("66.249.66.1")); !ok {
		t.Error("66.249.66.1 is not a Googlebot address in the snapshot")
	}
	if ok, _ := set.Contains(netip.MustParseAddr("192.0.2.1")); ok {
		t.Error("192.0.2.1 is a Googlebot address")
	}
	if s.Stale(s.Generated.Add(MaxAge)) || !s.Stale(s.Generated.Add(MaxAge+time.Second)) {
		t.Error("staleness boundary")
	}
}

func TestSnapshotRejects(t *testing.T) {
	c, _, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	one := func(v4 string) string {
		var b strings.Builder
		b.WriteString(`{"version":1,"generated":"2026-12-01T00:00:00Z","bots":{`)
		for i, bot := range c.Bots {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(`"` + bot.ID + `":{"sources":[],"v4":["` + v4 + `"],"v6":[]}`)
		}
		b.WriteString("}}")
		return b.String()
	}
	if _, err := ParseSnapshot([]byte(one("66.249.66.0/27")), c); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"wide":         one("66.0.0.0/8"),
		"private":      one("10.1.0.0/24"),
		"docs":         one("192.0.2.0/24"),
		"not masked":   one("66.249.66.1/24"),
		"not a net":    one("x"),
		"v6 under v4":  one("2001:4860::/64"),
		"no generated": strings.Replace(one("66.249.66.0/27"), `"generated":"2026-12-01T00:00:00Z",`, "", 1),
		"version":      strings.Replace(one("66.249.66.0/27"), `"version":1`, `"version":2`, 1),
		"unknown bot":  strings.Replace(one("66.249.66.0/27"), `"bots":{`, `"bots":{"zzz":{"sources":[],"v4":["66.249.66.0/27"],"v6":[]},`, 1),
		"missing bot":  strings.Replace(one("66.249.66.0/27"), `"googlebot":{"sources":[],"v4":["66.249.66.0/27"],"v6":[]},`, "", 1),
		"bad source":   strings.Replace(one("66.249.66.0/27"), `"sources":[]`, `"sources":[{"url":"http://x","sha256":"00"}]`, 1),
		"too large":    one("66.249.66.0/27") + strings.Repeat(" ", MaxSnapshotBytes),
		"unknown key":  strings.Replace(one("66.249.66.0/27"), `"version":1`, `"version":1,"x":1`, 1),
	}
	for name, raw := range bad {
		if _, err := ParseSnapshot([]byte(raw), c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	empty := strings.Replace(one("66.249.66.0/27"), `"v4":["66.249.66.0/27"]`, `"v4":[]`, 1)
	if _, err := ParseSnapshot([]byte(empty), c); err == nil {
		t.Error("a bot without networks accepted")
	}
}

func TestCheckPrefix(t *testing.T) {
	for _, v := range []string{"66.249.64.0/19", "2001:4860:4801::/48", "157.55.39.0/24", "1.2.3.4/32"} {
		if err := CheckPrefix(netip.MustParsePrefix(v)); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
	for _, v := range []string{"8.0.0.0/7", "2001::/16", "127.0.0.1/32", "100.64.1.0/24", "169.254.1.1/32", "172.16.5.0/24",
		"192.168.1.0/24", "::1/128", "fd00::/64", "fe80::/64", "::ffff:1.2.3.4/128", "198.51.100.0/24", "203.0.113.5/32", "2001:db8::/48"} {
		if err := CheckPrefix(netip.MustParsePrefix(v)); err == nil {
			t.Errorf("%s accepted", v)
		}
	}
	if CheckPrefix(netip.Prefix{}) == nil {
		t.Error("zero prefix accepted")
	}
}

func TestNameserver(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.11":                         "127.0.0.11:53",
		"[2001:db8::1]":                      "[2001:db8::1]:53",
		"2001:db8::1":                        "[2001:db8::1]:53",
		"1.1.1.1:5353":                       "1.1.1.1:5353",
		"[2001:db8::1]:5353 1.1.1.1":         "[2001:db8::1]:5353",
		"valid=30s 9.9.9.9 ipv6=off":         "9.9.9.9:53",
		"  127.0.0.11   8.8.8.8 valid=10s  ": "127.0.0.11:53",
	} {
		a, p, ok := Nameserver(in)
		if !ok || netip.AddrPortFrom(a, p).String() != want {
			t.Errorf("%q: %v %d %v, want %s", in, a, p, ok, want)
		}
	}
	for _, in := range []string{"", "dns.example", "dns.example:53 1.1.1.1", "1.1.1.1:0", "fe80::1%eth0", "valid=30s"} {
		if _, _, ok := Nameserver(in); ok {
			t.Errorf("%q usable", in)
		}
	}
}
