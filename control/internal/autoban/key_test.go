package autoban

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBanKeys(t *testing.T) {
	for _, c := range []struct{ ip, key, gw string }{
		{"192.0.2.7", "192.0.2.7", "192.0.2.7"},
		{"::ffff:192.0.2.7", "192.0.2.7", "192.0.2.7"},
		// must match the gateway's ipkey.client() (gateway/test/ipkey_test.lua)
		{"2001:db8:1:2:aaaa::1", "2001:db8:1:2::/64", "2001:0db8:0001:0002"},
		{"2001:DB8:1:2:bbbb:cccc:dddd:eeee", "2001:db8:1:2::/64", "2001:0db8:0001:0002"},
		{"nope", "", ""},
	} {
		if got := BanKey(c.ip); got != c.key {
			t.Errorf("BanKey(%q) = %q, want %q", c.ip, got, c.key)
		}
		if got := GatewayKey(c.key); got != c.gw {
			t.Errorf("GatewayKey(%q) = %q, want %q", c.key, got, c.gw)
		}
	}
	// manual bans of single addresses keep their exact key
	if got := GatewayKey("2001:db8::1"); got != "2001:db8::1" {
		t.Errorf("exact IPv6: %q", got)
	}
	// hits from the gateway: address or /64 key
	for in, want := range map[string]string{"192.0.2.7": "192.0.2.7", "2001:0db8:0001:0002": "2001:db8:1:2::/64", "2001:db8::5": "2001:db8::/64", "x:y": ""} {
		if got := parseHitKey(in); got != want {
			t.Errorf("parseHitKey(%q) = %q, want %q", in, got, want)
		}
	}
	_, ex, _ := net.ParseCIDR("2001:db8:1:2::5/128")
	if !exemptKey("2001:db8:1:2::/64", []*net.IPNet{ex}) {
		t.Error("a /64 containing an exempt address must not be banned")
	}
	if exemptKey("2001:db8:1:3::/64", []*net.IPNet{ex}) || !exemptKey("127.0.0.1", nil) {
		t.Error("exemptKey")
	}
}

// TestGatewayKeyRoundTrip: for every address the gateway may report, the key
// corvus-control pushes for its ban is the key the gateway looks up (ipkey.client;
// gateway/test/ipkey_test.lua reads the same table). Manual bans of an IPv4-mapped
// address are stored in IPv4 form too (api createBan uses net.IP.String).
func TestGatewayKeyRoundTrip(t *testing.T) {
	data, err := os.ReadFile("../../../gateway/test/testdata/clientkeys.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, line := range strings.Split(string(data), "\n") {
		addr, key, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		rows++
		if got := GatewayKey(BanKey(addr)); got != key {
			t.Errorf("automatic ban of %q pushed as %q, the gateway looks up %q", addr, got, key)
		}
		if ip := net.ParseIP(addr); ip.To4() != nil {
			if got := GatewayKey(ip.String()); got != key {
				t.Errorf("manual ban of %q pushed as %q, the gateway looks up %q", addr, got, key)
			}
		}
	}
	if rows < 5 {
		t.Fatalf("round-trip table: %d rows", rows)
	}
}

func TestKeyNet(t *testing.T) {
	for _, c := range []struct {
		name, key, want string
		ipLen           int
	}{
		{"IPv4 address", "192.0.2.7", "192.0.2.7/32", 4},
		{"IPv4-mapped IPv6 address", "::ffff:192.0.2.7", "192.0.2.7/32", 4},
		{"IPv6 address", "2001:db8::1", "2001:db8::1/128", 0},
		{"IPv6 CIDR", "2001:db8:1:2::/64", "2001:db8:1:2::/64", 0},
		{"normalized IPv4 CIDR", "10.1.2.3/8", "10.0.0.0/8", 0},
		{"empty key", "", "", 0},
		{"invalid key", "nope", "", 0},
		{"invalid CIDR prefix", "1.2.3.4/33", "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := keyNet(c.key)
			if c.want == "" {
				if n != nil {
					t.Fatalf("keyNet(%q) = %v, want nil", c.key, n)
				}
				return
			}
			if n == nil {
				t.Fatalf("keyNet(%q) = nil, want %q", c.key, c.want)
			}
			if got := n.String(); got != c.want {
				t.Errorf("keyNet(%q).String() = %q, want %q", c.key, got, c.want)
			}
			if c.ipLen != 0 && len(n.IP) != c.ipLen {
				t.Errorf("keyNet(%q).IP length = %d, want %d", c.key, len(n.IP), c.ipLen)
			}
		})
	}
}

// Detections from several addresses of one IPv6 /64 add up to one ban of the /64,
// which the gateway gets under its /64 key.
func TestAutoBanIPv6Prefix(t *testing.T) {
	s, tc, st := setup(t)
	ctx := context.Background()
	set := DefaultSettings()
	raw, _ := json.Marshal(set)
	_ = st.SetMeta(ctx, "autoban", string(raw))
	now := time.Now()
	attacks(tc, "2001:db8:1:2::a", set.Threshold/2+1, now)
	attacks(tc, "2001:db8:1:2::b", set.Threshold/2+1, now)
	got := s.Evaluate(ctx, now)
	if len(got) != 1 || got[0] != "2001:db8:1:2::/64" {
		t.Fatalf("banned %v", got)
	}
	var body map[string]any
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
	}))
	defer gw.Close()
	s.PushURL = gw.URL
	if err := s.Push(ctx, now); err != nil {
		t.Fatal(err)
	}
	if ips, _ := body["ips"].(map[string]any); ips["2001:0db8:0001:0002"] == nil {
		t.Fatalf("pushed %v", body["ips"])
	}
}
