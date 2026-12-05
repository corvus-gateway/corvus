package alerts

import (
	"context"
	"encoding/json"
	"testing"
)

// Rules that count per client IP read the hour of per-IP counts the collector keeps:
// their window is at most an hour (a longer stored one is read as an hour); the
// per-host rules keep the full day.
func TestPerIPRuleWindowAtMostOneHour(t *testing.T) {
	for _, id := range []string{"attack_source", "scan_suspect"} {
		s := DefaultSettings()
		s.Rules[id] = Rule{Enabled: true, Severity: "warning", Threshold: 10, WindowS: 3600}
		if err := s.Validate(); err != nil {
			t.Fatalf("%s one hour: %v", id, err)
		}
		s.Rules[id] = Rule{Enabled: true, Severity: "warning", Threshold: 10, WindowS: 7200}
		if err := s.Validate(); err == nil {
			t.Fatalf("%s: window over an hour accepted", id)
		}
	}
	s := DefaultSettings()
	s.Rules["exploit"] = Rule{Enabled: true, Severity: "warning", Threshold: 10, WindowS: 86400}
	if err := s.Validate(); err != nil {
		t.Fatalf("per-host rule, one day: %v", err)
	}

	e, _, _, _ := setup(t)
	ctx := context.Background()
	stored := DefaultSettings()
	stored.Rules["attack_source"] = Rule{Enabled: true, Severity: "warning", Threshold: 10, WindowS: 86400}
	stored.Rules["exploit"] = Rule{Enabled: true, Severity: "warning", Threshold: 10, WindowS: 86400}
	raw, _ := json.Marshal(stored)
	if err := e.Store.SetMeta(ctx, "alert_settings", string(raw)); err != nil {
		t.Fatal(err)
	}
	got := Load(ctx, e.Store)
	if w := got.Rules["attack_source"].WindowS; w != 3600 {
		t.Fatalf("stored attack_source window loaded as %d s", w)
	}
	if w := got.Rules["exploit"].WindowS; w != 86400 {
		t.Fatalf("stored exploit window loaded as %d s", w)
	}
}
