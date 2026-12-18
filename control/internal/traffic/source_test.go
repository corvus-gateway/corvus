package traffic

import (
	"fmt"
	"testing"
	"time"
)

// Per-IP counts for automatic bans survive a flood of other events that overflows the
// display ring (eventCap entries).
func TestEventsByIPSurvivesFlood(t *testing.T) {
	c := New()
	now := time.Now().Truncate(10 * time.Second).Add(-5 * time.Minute)
	for i := 0; i < 30; i++ {
		c.Add(&Record{T: float64(now.Unix()) + float64(i), H: "shop.example.com", U: fmt.Sprintf("/a%d", i), S: 403, IP: "203.0.113.9", X: "sqli"})
	}
	for i := 0; i < 3*eventCap; i++ {
		c.Add(&Record{T: float64(now.Unix()) + 40 + float64(i%60), H: "shop.example.com", U: fmt.Sprintf("/n%d", i), S: 403, IP: fmt.Sprintf("198.51.100.%d", i%250), X: "sqli"})
	}
	got := c.EventsByIP(now.Add(-time.Second), "blocked_exploit")["203.0.113.9"]
	if got == nil || got.Count != 30 || !got.Hosts["shop.example.com"] {
		t.Fatalf("attacker activity = %+v, want 30", got)
	}
	if after := c.EventsByIP(now.Add(35*time.Second), "blocked_exploit")["203.0.113.9"]; after != nil {
		t.Fatalf("events from before since were counted: %+v", after)
	}
}

// Only the detections bans and alerts act on are kept per address, and the number of
// addresses in all slots together is bounded.
func TestSourceSlotsBounded(t *testing.T) {
	c := &Collector{}
	now := time.Now().Unix()
	c.countSource(now, "banned", "a.example", "2001:db8::1", 1)
	c.countSource(now, "rate_limited", "a.example", "2001:db8::2", 1)
	if c.srcN != 0 {
		t.Fatalf("kinds nobody reads are tracked: %d", c.srcN)
	}
	// an old, full hour that nothing has overwritten
	old := now - 2*srcSlots*srcStep
	for i := 0; c.srcN < srcTotalCap; i++ {
		c.countSource(old+int64(i%srcSlots)*srcStep, "blocked_rule", "a.example", fmt.Sprint("198.51.100.", i), 1)
	}
	c.countSource(old+5*srcStep, "blocked_rule", "a.example", "203.0.113.1", 1)
	if c.srcN > srcTotalCap {
		t.Fatalf("over the cap: %d", c.srcN)
	}
	// new events are still counted: the stale slots make room
	c.countSource(now, "blocked_rule", "a.example", "203.0.113.9", 3)
	got := c.EventsByIP(time.Unix(now-srcStep, 0), SourceKinds...)["203.0.113.9"]
	if got == nil || got.Count != 3 {
		t.Fatalf("event after a full hour: %+v (tracked %d)", got, c.srcN)
	}
	n := 0
	for i := range c.src {
		n += len(c.src[i].ips)
	}
	if n != c.srcN {
		t.Fatalf("srcN %d, slots hold %d", c.srcN, n)
	}
}

// A flood of new client addresses (an IPv6 attacker rotating /64s) must neither push out
// a client that keeps attacking nor stop new clients from being counted: when the
// limits are reached the clients with the fewest detections make room. The addresses
// of one /64 count as one client.
func TestSourceSlotsEvictFewestDetections(t *testing.T) {
	c := &Collector{}
	now := time.Now().Unix()
	now -= now % srcStep
	start := now - (srcSlots-2)*srcStep
	for i := 0; i < 20; i++ {
		c.countSource(start, "blocked_exploit", "a.example", "203.0.113.9", 1)
	}
	// one detection each from 300,000 /64s spread over the hour
	for i := 0; i < 300000; i++ {
		ts := start + int64(i%(srcSlots-2))*srcStep
		c.countSource(ts, "blocked_rule", "a.example", fmt.Sprintf("2001:db8:%x:%x::1", i/65536, i%65536), 1)
	}
	if c.srcN > srcTotalCap {
		t.Fatalf("over the cap: %d", c.srcN)
	}
	// a new attacker after the flood is counted, and its addresses of one /64 add up
	for i := 0; i < 15; i++ {
		c.countSource(now, "blocked_exploit", "a.example", fmt.Sprintf("2001:db8:ffff:1::%x", i+1), 1)
	}
	got := c.EventsByIP(time.Unix(start, 0), SourceKinds...)
	if a := got["203.0.113.9"]; a == nil || a.Count != 20 {
		t.Fatalf("attacker before the flood: %+v", a)
	}
	if a := got["2001:db8:ffff:1::/64"]; a == nil || a.Count != 15 {
		t.Fatalf("attacker after the flood: %+v", a)
	}
	if c.EvictedClients() == 0 {
		t.Fatal("evictions not counted")
	}
	n := 0
	for i := range c.src {
		n += len(c.src[i].ips)
	}
	if n != c.srcN {
		t.Fatalf("srcN %d, slots hold %d", c.srcN, n)
	}
}

func TestClientKey(t *testing.T) {
	for in, want := range map[string]string{
		"192.0.2.7":            "192.0.2.7",
		"::ffff:192.0.2.7":     "192.0.2.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:DB8:1:2::":       "2001:db8:1:2::/64",
		"fe80::1%eth0":         "",
		"nope":                 "",
		"":                     "",
	} {
		if got := ClientKey(in); got != want {
			t.Errorf("ClientKey(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"::ffff:192.0.2.7":        "192.0.2.7",
		"0:0:0:0:0:ffff:c000:207": "192.0.2.7",
		"::1":                     "::1",
		"2001:db8::1":             "2001:db8::1",
		"192.0.2.7":               "192.0.2.7",
		"0.0.0.1":                 "0.0.0.1",
		"":                        "",
	} {
		if got := clientAddr(in); got != want {
			t.Errorf("clientAddr(%q) = %q, want %q", in, got, want)
		}
	}
}
