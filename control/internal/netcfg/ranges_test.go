package netcfg

import (
	"context"
	"net"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

func TestFetchCloudflareRejectsBroadOrMixedRanges(t *testing.T) {
	cases := map[string]*fakeTransport{
		"v4 everything":  cf(200, "173.245.48.0/20\n0.0.0.0/0\n", "2400:cb00::/32", 200),
		"v6 everything":  cf(200, "173.245.48.0/20", "::/0\n", 200),
		"v4 in v6 list":  cf(200, "173.245.48.0/20", "10.0.0.0/8\n", 200),
		"v6 in v4 list":  cf(200, "2400:cb00::/32", "2400:cb00::/32", 200),
		"v6 only mapped": cf(200, "173.245.48.0/20", "::ffff:0:0/96\n", 200),
	}
	for name, ft := range cases {
		t.Run(name, func(t *testing.T) {
			useTransport(t, ft)
			if got, err := FetchCloudflare(context.Background()); err == nil {
				t.Fatalf("accepted: %+v", got)
			}
		})
	}
}

func TestCloudflareIgnoresBroadStoredSnapshot(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	for _, c := range []store.CloudflareIPs{
		{IPv4: []string{"0.0.0.0/0"}, IPv6: []string{"2400::/16"}, Source: "remote"},
		{IPv4: []string{"1.0.0.0/8"}, IPv6: []string{"::/0"}, Source: "remote"},
		{IPv4: []string{"not-a-cidr"}, Source: "remote"},
	} {
		_ = st.SetCloudflareIPs(ctx, c)
		if got := Cloudflare(ctx, st); got.Source != "builtin" {
			t.Fatalf("%v: stored snapshot used: %+v", c, got)
		}
	}
}

func TestEmbeddedIPv4(t *testing.T) {
	cases := []struct {
		ip         string
		v4         string
		transition bool
	}{
		{"64:ff9b::7f00:1", "127.0.0.1", true},
		{"64:ff9b::a9fe:a9fe", "169.254.169.254", true},
		{"2002:7f00:1::1", "127.0.0.1", true},
		{"2002:0808:0808::", "8.8.8.8", true},
		{"64:ff9b:1::7f00:1", "", true},
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", "", true},
		{"2001:db8::1", "", false},
		{"2606:4700::1", "", false},
		{"8.8.8.8", "", false},
		{"::ffff:127.0.0.1", "", false},
	}
	for _, c := range cases {
		v4, tr := EmbeddedIPv4(net.ParseIP(c.ip))
		got := ""
		if v4 != nil {
			got = v4.String()
		}
		if got != c.v4 || tr != c.transition {
			t.Errorf("%s: got %q %v, want %q %v", c.ip, got, tr, c.v4, c.transition)
		}
	}
	if v4, tr := EmbeddedIPv4(net.IP{1, 2}); v4 != nil || tr {
		t.Fatal("invalid IP")
	}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(strings.ToLower(r.(error).Error()), "invalid") {
			t.Fatalf("mustCIDR: %v", r)
		}
	}()
	mustCIDR("bad")
}

func TestBlockedDialAddr(t *testing.T) {
	cases := []struct {
		addr          string
		allowLoopback bool
		want          bool
	}{
		{"169.254.1.1:443", false, true},    // link-local v4
		{"169.254.169.254:80", false, true}, // cloud metadata
		{"169.254.169.254:80", true, true},  // allowLoopback covers loopback only
		{"[fe80::1]:443", false, true},      // link-local v6
		{"[fe80::1%eth0]:443", false, true}, // the zone is not part of the address
		{"[fe80::1%eth0]:443", true, true},
		{"[::ffff:169.254.169.254]:80", false, true},
		{"[64:ff9b::a9fe:a9fe]:80", false, true},                   // NAT64 of the metadata address
		{"[2002:a9fe:a9fe::1]:80", false, true},                    // 6to4 of the metadata address
		{"[64:ff9b:1::1]:80", false, true},                         // local-use NAT64: IPv4 part unreadable
		{"[2001:0:4136:e378:8000:63bf:3fff:fdd2]:80", false, true}, // Teredo
		{"127.0.0.1:8080", false, true},
		{"127.0.0.1:8080", true, false},
		{"127.8.9.10:1", false, true},
		{"[::1]:8080", false, true},
		{"[::1]:8080", true, false},
		{"[::1%lo]:8080", true, false},
		{"[::ffff:127.0.0.1]:8080", false, true},
		{"[::ffff:127.0.0.1]:8080", true, false},
		{"[64:ff9b::7f00:1]:80", false, true}, // NAT64 of loopback follows loopback
		{"[64:ff9b::7f00:1]:80", true, false},
		{"10.0.0.5:443", false, false}, // private ranges stay reachable
		{"172.16.3.4:443", false, false},
		{"192.168.1.10:443", false, false},
		{"100.64.0.1:443", false, false},
		{"[fd00::1]:443", false, false},
		{"[64:ff9b::a00:5]:443", false, false}, // NAT64 of a private address
		{"[2002:808:808::1]:443", false, false},
		{"8.8.8.8:443", false, false},
		{"[2606:4700::1]:443", false, false},
		{"0.0.0.0:80", false, true}, // unspecified
		{"0.0.0.0:80", true, true},
		{"[::]:80", false, true},
		{"224.0.0.1:80", false, true}, // multicast
		{"239.255.255.250:1900", false, true},
		{"[ff01::1]:80", false, true},
		{"[ff02::1]:80", false, true},
		{"[ff0e::1]:80", true, true},
		{"", true, true}, // anything that is not a literal ip:port is refused
		{"garbage", true, true},
		{"idp.example.com:443", true, true},
		{"localhost:80", true, true},
		{"10.0.0.5", false, true},
		{"10.0.0.5:", false, true},
		{"10.0.0.5:99999", false, true},
		{"fe80::1:443", false, true},
		{"[10.0.0.5:443", false, true},
		{"/run/idp.sock", true, true},
	}
	for _, c := range cases {
		if got := BlockedDialAddr(c.addr, c.allowLoopback); got != c.want {
			t.Errorf("BlockedDialAddr(%q, %v) = %v, want %v", c.addr, c.allowLoopback, got, c.want)
		}
	}
	if !BlockedDest(netip.Addr{}, true) {
		t.Error("the zero Addr must be refused")
	}
	if BlockedDest(netip.MustParseAddr("10.0.0.5"), false) || !BlockedDest(netip.MustParseAddr("fe80::1%eth0"), true) {
		t.Error("BlockedDest")
	}
}
