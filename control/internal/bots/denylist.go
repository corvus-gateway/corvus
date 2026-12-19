package bots

import (
	"fmt"
	"net/netip"
	"strings"
)

// Prefix limits of the snapshot: a vendor list that names a network wider than these, or
// one of the private, reserved and documentation ranges below, is refused (a broken or
// tampered list must not make large parts of the internet "verified").
const (
	MinBitsV4 = 16
	MinBitsV6 = 32
)

// bogons are the networks a crawler or monitor never connects from.
var bogons = mustPrefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"::/8", // ::, ::1, IPv4-compatible and IPv4-mapped (::ffff:0:0/96)
	"64:ff9b::/96", "100::/64", "2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8",
)

func mustPrefixes(s ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(s))
	for i, v := range s {
		out[i] = netip.MustParsePrefix(v)
	}
	return out
}

// CheckPrefix refuses a network the snapshot must not carry: wider than /16 (IPv4) or
// /32 (IPv6), or overlapping a private, reserved or documentation range.
func CheckPrefix(p netip.Prefix) error {
	if !p.IsValid() {
		return fmt.Errorf("invalid network")
	}
	a := p.Addr()
	if a.Zone() != "" || a.Is4In6() {
		return fmt.Errorf("%s: zones and IPv4-mapped networks are not allowed", p)
	}
	if a.Is4() && p.Bits() < MinBitsV4 {
		return fmt.Errorf("%s: wider than /%d", p, MinBitsV4)
	}
	if a.Is6() && p.Bits() < MinBitsV6 {
		return fmt.Errorf("%s: wider than /%d", p, MinBitsV6)
	}
	for _, b := range bogons {
		if b.Overlaps(p) {
			return fmt.Errorf("%s: private, reserved or documentation range (%s)", p, b)
		}
	}
	return nil
}

// cloudCustomers are domains under which customers of a cloud or hosting provider choose
// their own reverse DNS names. A reverse DNS suffix under one of them would let anyone
// who rents a server there pass as the bot.
var cloudCustomers = []string{
	"googleusercontent.com", "amazonaws.com", "compute.amazonaws.com", "cloudapp.azure.com",
	"cloudapp.net", "azurewebsites.net", "linodeusercontent.com", "members.linode.com",
	"vultrusercontent.com", "digitaloceanspaces.com", "hetzner.cloud", "your-server.de",
	"contaboserver.net", "ovh.net", "ip-ptr.tech", "oraclecloud.com", "fastly.net",
	"herokuapp.com", "vercel.app", "netlify.app", "workers.dev", "pages.dev",
}

// DeniedSuffix reports whether a reverse DNS suffix is (or is under, or contains) a
// domain whose names cloud customers choose themselves.
func DeniedSuffix(s string) bool {
	s = strings.TrimSuffix(strings.ToLower(s), ".")
	for _, d := range cloudCustomers {
		if s == d || strings.HasSuffix(s, "."+d) || strings.HasSuffix(d, "."+s) {
			return true
		}
	}
	return false
}
