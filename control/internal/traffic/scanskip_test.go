package traffic

import (
	"strings"
	"testing"
	"time"
)

// SetScanSkip leaves chosen hosts/paths out of the per-IP scanner count only (#555):
// requests and the host's 4xx totals are unchanged.
func TestScanSkip(t *testing.T) {
	c := New()
	now := time.Now()
	ts := float64(now.Unix())
	c.SetScanSkip(func(host, path string) bool { return host == "h" && strings.HasPrefix(path, "/auth/") })
	c.Add(&Record{T: ts, H: "h", U: "/auth/token", S: 401, IP: "3.3.3.3"})
	c.Add(&Record{T: ts, H: "h", U: "/auth/token", S: 401, IP: "3.3.3.3"})
	c.Add(&Record{T: ts, H: "h", U: "/other", S: 404, IP: "3.3.3.3"})
	c.Add(&Record{T: ts, H: "g", U: "/auth/token", S: 401, IP: "3.3.3.3"})
	if a := c.IPCounts(time.Minute, now)["3.3.3.3"]; a.Requests != 4 || a.S4xx != 2 {
		t.Errorf("IP activity: %+v", a)
	}
	if s := c.SummaryFor(time.Minute, "", now); s.S4xx != 4 {
		t.Errorf("summary counts every 4xx: %+v", s)
	}
	c.SetScanSkip(nil)
	c.Add(&Record{T: ts, H: "h", U: "/auth/token", S: 401, IP: "3.3.3.3"})
	if a := c.IPCounts(time.Minute, now)["3.3.3.3"]; a.S4xx != 3 {
		t.Errorf("after clearing: %+v", a)
	}
}
