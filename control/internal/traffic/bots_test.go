package traffic

import (
	"slices"
	"testing"
	"time"
)

func TestClassifyBot(t *testing.T) {
	for _, tc := range []struct {
		name    string
		r       Record
		blocked bool
		kinds   []string
	}{
		{"fake bot blocked", Record{S: 403, R: "bot:block", BOT: "f:googlebot"}, true, []string{"blocked_bot"}},
		{"fake bot challenged", Record{S: 403, R: "bot:challenge", BOT: "f:googlebot"}, false, []string{"challenge_issued"}},
		{"verified bot let through", Record{S: 200, R: "ua:bot", BOT: "v:googlebot"}, false, []string{"bot_verified_pass"}},
		{"retry while checking", Record{S: 503, R: "ua:bot_retry", BOT: "p:googlebot"}, false, []string{"bot_retry"}},
		{"fake bot logged", Record{S: 200, BOT: "f:bingbot"}, false, []string{"bot_fake"}},
		{"fake bot under attack", Record{S: 403, R: "ua:challenge", BOT: "f:bingbot"}, false, []string{"challenge_issued", "bot_fake"}},
		{"unknown verdict", Record{S: 200, BOT: "u:googlebot"}, false, nil},
		{"verified, no action", Record{S: 200, BOT: "v:googlebot"}, false, nil},
		{"other 503", Record{S: 503, R: "ua:challenge"}, false, []string{"challenge_issued", "server_error"}},
	} {
		blocked, kinds := classify(&tc.r)
		if blocked != tc.blocked || !slices.Equal(kinds, tc.kinds) {
			t.Errorf("%s: got %v %v, want %v %v", tc.name, blocked, kinds, tc.blocked, tc.kinds)
		}
	}
	if !slices.Contains(SourceKinds, "blocked_bot") {
		t.Fatal("blocked_bot is not a source kind")
	}
	for _, k := range []string{"bot_fake", "bot_verified_pass", "bot_retry", "challenge_issued"} {
		if slices.Contains(SourceKinds, k) {
			t.Errorf("%s must not count toward bans or alerts", k)
		}
	}
}

func TestBlockedBotCounted(t *testing.T) {
	c := New()
	now := time.Now()
	c.Add(&Record{T: float64(now.Unix()), H: "a.example", S: 403, IP: "203.0.113.7", R: "bot:block", BOT: "f:googlebot"})
	c.Add(&Record{T: float64(now.Unix()), H: "a.example", S: 200, IP: "203.0.113.8", BOT: "f:googlebot"})
	got := c.EventsByIP(now.Add(-time.Minute), SourceKinds...)
	if len(got) != 1 || got["203.0.113.7"] == nil || got["203.0.113.7"].Count != 1 {
		t.Fatalf("events by IP = %v, want one blocked_bot from 203.0.113.7", got)
	}
	var n uint64
	for _, hc := range c.Counters() {
		n += hc.Blocked["bot"]
	}
	if n != 1 {
		t.Fatalf("corvus_blocked_total{kind=bot} = %d, want 1", n)
	}
}

func TestLogLineBot(t *testing.T) {
	r := Record{S: 200, BOT: "v:googlebot"}
	if got := r.Line().BOT; got != "v:googlebot" {
		t.Fatalf("Line().BOT = %q", got)
	}
}
