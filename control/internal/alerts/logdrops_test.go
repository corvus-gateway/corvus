package alerts

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Access log records the gateway could not deliver raise the log_dropped alert: their
// security events never reached the other rules or the automatic bans.
func TestLogDroppedAlert(t *testing.T) {
	e, tc, h, _ := setup(t)
	ctx := context.Background()
	now := time.Now()
	evalWait(e, ctx, now)
	if h.n() != 0 {
		t.Fatalf("alert without dropped records: %d", h.n())
	}
	tc.NoteGatewayLogDrops("e1", 250, now)
	evalWait(e, ctx, now)
	if h.n() != 1 {
		t.Fatalf("want one log_dropped alert, got %d", h.n())
	}
	att := h.msgs[0]["attachments"].([]any)[0].(map[string]any)
	if !strings.Contains(att["title"].(string), "Access log records dropped") || !strings.Contains(att["text"].(string), "250 access log records") {
		t.Fatalf("payload: %v", att)
	}
	act := e.Active()
	if len(act) != 1 || act[0].Rule != "log_dropped" {
		t.Fatalf("active: %+v", act)
	}
}

func TestLogDroppedWindowLimit(t *testing.T) {
	s := DefaultSettings()
	r := s.Rules["log_dropped"]
	r.WindowS = 7200
	s.Rules["log_dropped"] = r
	if err := s.Validate(); err == nil {
		t.Fatal("a window longer than the kept hour accepted")
	}
}
