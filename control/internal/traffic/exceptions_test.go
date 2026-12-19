package traffic

import (
	"strings"
	"testing"
	"time"
)

// An "autoban" exception (flag "a" of $corvus_exc): the request is not counted against
// the client (source events for automatic bans and alerts, the scanner 4xx count); the
// refusal still counts as blocked in the request statistics.
func TestAutobanExceptionNotCounted(t *testing.T) {
	c := New()
	now := time.Now()
	ts := float64(now.Unix())
	c.Add(&Record{T: ts, H: "h", U: "/search", S: 403, X: "sqli", IP: "3.3.3.3", EXC: "a:12>autoban"})
	c.Add(&Record{T: ts, H: "h", U: "/hook", S: 404, IP: "3.3.3.3", EXC: "aw:12>autoban;12>waitroom"})
	c.Add(&Record{T: ts, H: "h", U: "/x", S: 403, BD: "php-object:block", IP: "3.3.3.3", EXC: "a:12>autoban"})
	if a := c.EventsByIP(now.Add(-time.Minute), SourceKinds...)["3.3.3.3"]; a != nil {
		t.Errorf("source events counted: %+v", a)
	}
	if a := c.IPCounts(time.Minute, now)["3.3.3.3"]; a.Requests != 3 || a.S4xx != 0 {
		t.Errorf("scanner count: %+v", a)
	}
	if s := c.SummaryFor(time.Minute, "", now); s.Blocked != 2 {
		t.Errorf("refusals still blocked: %+v", s)
	}
	if n := c.EventCounts(now.Add(-time.Minute), "blocked_exploit", "blocked_body")["h"]; n != 0 {
		t.Errorf("host alert counts: %d", n)
	}

	// other flags, or none: counted as before
	c.Add(&Record{T: ts, H: "h", U: "/search", S: 403, X: "sqli", IP: "4.4.4.4", EXC: "c:12>challenge"})
	c.Add(&Record{T: ts, H: "h", U: "/missing", S: 404, IP: "4.4.4.4", EXC: ":r7>exploits"})
	if a := c.EventsByIP(now.Add(-time.Minute), SourceKinds...)["4.4.4.4"]; a == nil || a.Count != 1 {
		t.Errorf("source events without the flag: %+v", a)
	}
	if a := c.IPCounts(time.Minute, now)["4.4.4.4"]; a.S4xx != 2 {
		t.Errorf("scanner count without the flag: %+v", a)
	}
}

func TestExcFlags(t *testing.T) {
	for in, want := range map[string]string{
		"":                    "",
		"a:12>autoban":        "a",
		"abcrw:1>x":           "abcrw",
		":r7>body:php-object": "",
		"no colon":            "",
		"A:12>autoban":        "",
		"a b:1":               "",
		"w:62>waitroom;63>x":  "w",
	} {
		if got := ExcFlags(in); got != want {
			t.Errorf("ExcFlags(%q) = %q, want %q", in, got, want)
		}
	}
}

// A request id typed or pasted into the search box finds that request only, and the
// row carries the fields the console shows in the detail.
func TestLogsByRequestID(t *testing.T) {
	c := New()
	ts := float64(time.Now().Unix())
	rid := strings.Repeat("ab", 16)
	c.Add(&Record{T: ts, H: "h", M: "GET", U: "/a", S: 403, IP: "3.3.3.3", X: "sqli", RL: "-", R: "4:block", BN: "c",
		BD: "php-object:block", RID: rid, EXC: "c:12>challenge"})
	c.Add(&Record{T: ts, H: "h", M: "GET", U: "/" + rid, S: 200, IP: "3.3.3.4", RID: strings.Repeat("cd", 16)})
	got := c.Logs(LogQuery{Q: rid})
	if len(got) != 1 || got[0].Path != "/a" {
		t.Fatalf("by request id: %+v", got)
	}
	l := got[0]
	if l.Exploit != "sqli" || l.Rule != "sqli" || l.Body != "php-object:block" || l.RL != "" || l.SecRule != "4:block" ||
		l.Ban != "c" || l.RID != rid || l.EXC != "c:12>challenge" {
		t.Errorf("row fields: %+v", l)
	}
	if got := c.Logs(LogQuery{Q: rid[:31]}); len(got) != 1 || got[0].Path != "/"+rid {
		t.Errorf("not a request id: substring search: %+v", got)
	}
	if f, ok := c.FindRequest(rid); !ok || f.Path != "/a" {
		t.Errorf("FindRequest: %+v %v", f, ok)
	}
	c.MaskIPs = func() bool { return true }
	if f, ok := c.FindRequest(rid); !ok || f.IP != "3.3.3.0" {
		t.Errorf("FindRequest masked: %+v %v", f, ok)
	}
	for _, q := range []string{strings.Repeat("ef", 16), "x", strings.ToUpper(rid)} {
		if _, ok := c.FindRequest(q); ok {
			t.Errorf("FindRequest(%q) found something", q)
		}
	}
}
