package traffic

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Per-host counts for the host alerts must not depend on the display ring: events on
// other hosts, paths or from many clients push entries out of it, not out of the counts.
func TestEventCountsSurviveDisplayRing(t *testing.T) {
	c := New()
	now := time.Now()
	ts := float64(now.Unix())
	for i := 0; i < 30; i++ {
		c.Add(&Record{T: ts - 60, H: "a.example", U: "/x", S: 403, IP: "203.0.113.1", X: "sqli"})
	}
	// a wide rate-limit burst on another host: more distinct entries than the ring holds
	for i := 0; i < 2*eventCap; i++ {
		c.Add(&Record{T: ts, H: "b.example", U: "/", S: 429, IP: fmt.Sprintf("10.0.%d.%d", i/250, i%250)})
	}
	if n := len(c.events); n > eventCap {
		t.Fatalf("display ring over its cap: %d", n)
	}
	since := now.Add(-5 * time.Minute)
	if got := c.EventCounts(since, "blocked_exploit")["a.example"]; got != 30 {
		t.Fatalf("exploits on a.example: %d, want 30", got)
	}
	if got := c.EventCounts(since, "rate_limited")["b.example"]; got != 2*eventCap {
		t.Fatalf("rate limited on b.example: %d, want %d", got, 2*eventCap)
	}
}

// Windows longer than the hour of 10-second slots are counted from the day of 5-minute
// slots; events older than the window are left out.
func TestEventCountsLongWindow(t *testing.T) {
	c := New()
	now := time.Now()
	for _, ago := range []time.Duration{3 * time.Hour, 30 * time.Minute, 0} {
		c.Add(&Record{T: float64(now.Add(-ago).Unix()), H: "a.example", U: "/x", S: 403, IP: "203.0.113.1", X: "sqli"})
	}
	for _, tc := range []struct {
		win  time.Duration
		want int64
	}{{24 * time.Hour, 3}, {2 * time.Hour, 2}, {time.Hour, 2}, {10 * time.Minute, 1}} {
		if got := c.EventCounts(now.Add(-tc.win), "blocked_exploit")["a.example"]; got != tc.want {
			t.Errorf("window %v: %d, want %d", tc.win, got, tc.want)
		}
	}
	// restored history counts too
	d := New()
	d.RestoreEvents([]Event{{TS: float64(now.Add(-2 * time.Minute).Unix()), Kind: "rate_limited", Host: "a.example", IP: "198.51.100.1", Count: 7}})
	if got := d.EventCounts(now.Add(-5*time.Minute), "rate_limited")["a.example"]; got != 7 {
		t.Fatalf("restored events: %d, want 7", got)
	}
}

// A minute full of distinct client IPs must not freeze the request and 4xx counts of
// the clients already tracked (scanner detection).
func TestIPCountsKeepCountingWhenMinuteFull(t *testing.T) {
	c := New()
	now := time.Now().Truncate(time.Minute).Add(30 * time.Second)
	ts := float64(now.Unix())
	c.Add(&Record{T: ts, H: "h", U: "/a", S: 404, IP: "203.0.113.7"})
	c.Add(&Record{T: ts, H: "h", U: "/a", S: 404, IP: "203.0.113.7"})
	for i := 0; i < 2*ipCap; i++ {
		c.Add(&Record{T: ts, H: "h", U: "/", S: 200, IP: fmt.Sprintf("2001:db8:%x:%x::1", i/65536, i%65536)})
	}
	for i := 0; i < 4; i++ {
		c.Add(&Record{T: ts, H: "h", U: "/b", S: 404, IP: "203.0.113.7"})
	}
	// a client that arrives after the minute filled is counted too
	c.Add(&Record{T: ts, H: "h", U: "/c", S: 404, IP: "198.51.100.1"})
	a := c.IPCounts(time.Minute, now)
	if got := a["203.0.113.7"]; got.Requests != 6 || got.S4xx != 6 {
		t.Fatalf("tracked client after the minute filled: %+v", got)
	}
	if got := a["198.51.100.1"]; got.Requests != 1 || got.S4xx != 1 {
		t.Fatalf("new client after the minute filled: %+v", got)
	}
	if len(a) > ipCap {
		t.Fatalf("clients tracked: %d, limit %d", len(a), ipCap)
	}
	if c.EvictedClients() == 0 {
		t.Fatal("evictions not counted")
	}
}

// Request counts are kept per client key: the addresses of one IPv6 /64 add up, and an
// IPv4-mapped address counts for its IPv4 address.
func TestIPCountsPerClientKey(t *testing.T) {
	c := New()
	now := time.Now().Truncate(time.Minute).Add(30 * time.Second)
	ts := float64(now.Unix())
	for i := 0; i < 50; i++ {
		c.Add(&Record{T: ts, H: "h", U: "/", S: 404, IP: fmt.Sprintf("2001:db8:1:2::%x", i)})
	}
	c.Add(&Record{T: ts, H: "h", U: "/", S: 404, IP: "::ffff:192.0.2.7"})
	c.Add(&Record{T: ts, H: "h", U: "/", S: 404, IP: "192.0.2.7"})
	a := c.IPCounts(time.Minute, now)
	if got := a["2001:db8:1:2::/64"]; got.S4xx != 50 {
		t.Fatalf("IPv6 /64: %+v", got)
	}
	if got := a["192.0.2.7"]; got.S4xx != 2 {
		t.Fatalf("IPv4 with its mapped form: %+v (all: %v)", got, a)
	}
	for _, l := range c.Logs(LogQuery{Limit: 1000}) {
		if strings.Contains(l.IP, "ffff") {
			t.Fatalf("mapped address not shown in IPv4 form: %+v", l)
		}
	}
}
