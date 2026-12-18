package traffic

import (
	"testing"
	"time"
)

// Requests refused because the client is banned do not count toward "under attack".
func TestWindowIgnoresBanned(t *testing.T) {
	c := New()
	now := time.Now().Truncate(10 * time.Second)
	for i := 0; i < 30; i++ {
		ts := float64(now.Add(-20 * time.Second).Unix())
		c.Add(&Record{T: ts, H: "shop.example.com", U: "/", S: 200, IP: "198.51.100.1"})
		for j := 0; j < 4; j++ {
			c.Add(&Record{T: ts, H: "shop.example.com", U: "/x", S: 403, IP: "203.0.113.9", BN: "1"})
		}
	}
	w := c.Sample("shop.example.com", 30*time.Second, now)
	req, blocked := w.Requests, w.Blocked
	if req != 30 || blocked != 0 {
		t.Fatalf("requests=%d blocked=%d, want 30 and 0", req, blocked)
	}
}

// Distinct clients: a client weighs one however many requests it sends, an IPv6 /48 and
// an IPv4-mapped address count as one client, and requests of clients the active
// "under attack" challenge stops (BN "c") are left out of the counted share.
func TestSampleClients(t *testing.T) {
	c := New()
	now := time.Now().Truncate(10 * time.Second)
	ts := float64(now.Add(-20 * time.Second).Unix())
	add := func(ip string, status int, bn string) {
		c.Add(&Record{T: ts, H: "shop.example.com", U: "/", S: status, IP: ip, BN: bn})
	}
	add("198.51.100.1", 200, "") // not tracked yet
	if w := c.Sample("shop.example.com", 30*time.Second, now); w.Tracked || w.Clients != 0 {
		t.Fatalf("untracked host: %+v", w)
	}
	c.TrackClients([]string{"shop.example.com"})
	for i := 0; i < 50; i++ {
		add("203.0.113.9", 429, "")
	}
	add("2001:db8:1:2::1", 200, "")
	add("2001:db8:1:2::2", 429, "")
	add("2001:db8:1:ffff::3", 429, "") // another /64 of the same /48: the same client
	add("::ffff:203.0.113.9", 200, "")
	add("192.0.2.7", 429, "c") // challenged client
	add("192.0.2.8", 403, "1") // banned client
	w := c.Sample("shop.example.com", 30*time.Second, now)
	if !w.Tracked || w.Clients != 2 || w.BlockedClients != 2 {
		t.Fatalf("clients: %+v", w)
	}
	if w.Requests != 56 || w.Counted != 55 || w.Blocked != 52 {
		t.Fatalf("requests: %+v", w)
	}
	c.TrackClients(nil)
	if w := c.Sample("shop.example.com", 30*time.Second, now); w.Tracked {
		t.Fatal("still tracked")
	}
}

// Normal is the host's average volume per window over the rest of the hour.
func TestSampleNormal(t *testing.T) {
	c := New()
	c.started = time.Unix(1_000_000, 0).Add(-2 * time.Hour)
	now := time.Unix(1_000_000, 0)
	for m := 1; m <= 50; m++ { // one request per minute before the window
		c.Add(&Record{T: float64(now.Add(-time.Duration(m)*time.Minute - 45*time.Second).Unix()), H: "a", S: 200, IP: "10.0.0.1"})
	}
	w := c.Sample("a", time.Minute, now)
	// 50 requests over the 59 minutes before the window: about 0.85 per minute
	if w.Normal < 0.8 || w.Normal > 0.9 {
		t.Fatalf("normal = %v", w.Normal)
	}
}
