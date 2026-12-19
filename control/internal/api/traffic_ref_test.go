package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/history"
	"corvus/control/internal/traffic"
)

// The reference a block or challenge page shows finds the request: in the recent log,
// else in the stored request log of that day; viewers may look it up, it is audited.
func TestTrafficLogRef(t *testing.T) {
	e := newFullEnv(t)
	viewer := e.as("viewer")
	recent, stored := strings.Repeat("ab", 16), strings.Repeat("cd", 16)
	e.s.Traffic.Add(&traffic.Record{T: float64(time.Now().Unix()), H: "h", M: "GET", U: "/recent", S: 403, IP: "203.0.113.9",
		RID: recent, EXC: "c:12>challenge"})

	w, m := e.zsAs(viewer, "GET", "/api/traffic/logs/ref/"+strings.ToUpper(recent), nil)
	if w.Code != 200 || m["source"] != "recent" || objOf(t, m, "item")["exc"] != "c:12>challenge" {
		t.Fatalf("recent: %d %s", w.Code, w.Body)
	}
	if !strings.Contains(strings.Join(auditActions(t, e.testEnv), " "), "traffic.logs_viewed") {
		t.Errorf("not audited: %v", auditActions(t, e.testEnv))
	}
	if w, _ := e.zsAs(viewer, "GET", "/api/traffic/logs/ref/xyz", nil); w.Code != 400 {
		t.Errorf("not a reference: %d", w.Code)
	}
	if w, _ := e.zsAs(viewer, "GET", "/api/traffic/logs/ref/"+stored, nil); w.Code != 404 {
		t.Errorf("no history: %d", w.Code)
	}

	dir := t.TempDir()
	h := &history.Service{Dir: dir, Store: e.s.Store, Collector: e.s.Traffic}
	if err := h.Open(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.s.History = h
	e.h = e.s.Handler()
	line, _ := json.Marshal(traffic.Record{T: 946771200, H: "h", U: "/stored", S: 403, IP: "203.0.113.9", RID: stored})
	if err := os.WriteFile(filepath.Join(dir, "logs", "access-2000-01-02.jsonl"), append(line, '\n'), 0o640); err != nil {
		t.Fatal(err)
	}
	w, m = e.zsAs(viewer, "GET", "/api/traffic/logs/ref/"+stored+"?t=946771200", nil)
	if w.Code != 200 || m["source"] != "history" || objOf(t, m, "item")["path"] != "/stored" {
		t.Fatalf("stored: %d %s", w.Code, w.Body)
	}
	if w, _ := e.zsAs(viewer, "GET", "/api/traffic/logs/ref/"+stored, nil); w.Code != 404 {
		t.Errorf("another day: %d", w.Code)
	}
	if w, _ := e.zsAs(viewer, "GET", "/api/traffic/logs/ref/"+stored+"?t=x", nil); w.Code != 400 {
		t.Errorf("bad time: %d", w.Code)
	}
	e.s.Traffic.MaskIPs = func() bool { return true }
	if _, m := e.zsAs(viewer, "GET", "/api/traffic/logs/ref/"+stored+"?t=946771200", nil); objOf(t, m, "item")["ip"] != "203.0.113.0" {
		t.Errorf("masked: %v", m)
	}

	// out of time: 504
	old := refLookupBudget
	refLookupBudget = 0
	defer func() { refLookupBudget = old }()
	if w, _ := e.zsAs(viewer, "GET", "/api/traffic/logs/ref/"+stored+"?t=946771200", nil); w.Code != 504 {
		t.Errorf("budget: %d %s", w.Code, w.Body)
	}
}
