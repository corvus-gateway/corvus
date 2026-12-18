package api

import (
	"strings"
	"testing"
	"time"
)

// Access log records the gateway could not deliver show in the overview (console status)
// and in /metrics.
func TestLogDropsInOverviewAndMetrics(t *testing.T) {
	e := newFullEnv(t)
	t.Cleanup(func() { tokenTouched.Range(func(k, _ any) bool { tokenTouched.Delete(k); return true }) })
	e.s.Traffic.NoteGatewayLogDrops("e1", 37, time.Now())

	m := e.must(200, "GET", "/api/overview", nil)
	gw := objOf(t, m, "gateway")
	if gw["log_dropped_1h"] != float64(37) || gw["log_dropped_total"] != float64(37) {
		t.Fatalf("overview gateway: %v", gw)
	}

	tok, _ := e.createToken("prom", "viewer", 0)
	w, _ := e.do("GET", "/metrics", nil, withBearer(tok))
	types, samples := parseProm(t, w.Body.String())
	if types["corvus_access_log_dropped_total"] != "counter" {
		t.Fatalf("family type: %q", types["corvus_access_log_dropped_total"])
	}
	found := false
	for _, s := range samples {
		if s.name == "corvus_access_log_dropped_total" {
			found = s.value == "37"
		}
	}
	if !found {
		t.Fatalf("sample missing or wrong:\n%s", grepLines(w.Body.String(), "dropped"))
	}
}

func grepLines(s, sub string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
