package history

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/traffic"
)

// A failed insert rolls the whole flush back, so each one has to say in the log what broke.
func TestFlushLogsFailedInserts(t *testing.T) {
	for _, tt := range []struct{ name, drop, want string }{
		{"events", "events", `msg="history flush events" err=`},
		{"rule events", "rule_events", `msg="history flush rule events" err=`},
		{"success", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			tc := traffic.New()
			s := newService(t, filepath.Join(dir, "history"), excStore(t, dir), tc)
			t.Cleanup(func() { s.db.Close() })
			now := time.Now()
			// Two minutes old, because events are only saved once their minute is over.
			tc.Add(&traffic.Record{T: float64(now.Add(-2 * time.Minute).Unix()), H: "h", U: "/", S: 403, IP: "198.51.100.1", R: "7:block"})
			if evs, _ := tc.EventsAfter(0, now); len(evs) == 0 {
				t.Fatal("the record made no event")
			}
			if evs, _ := tc.RuleEventsAfter(0); len(evs) == 0 {
				t.Fatal("the record made no rule event")
			}
			if tt.drop != "" {
				if _, err := s.db.Exec("DROP TABLE " + tt.drop); err != nil {
					t.Fatal(err)
				}
			}

			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })
			s.flush(ctx, now)

			got := buf.String()
			if tt.want == "" {
				if got != "" {
					t.Fatalf("a successful flush logged: %s", got)
				}
				return
			}
			if !strings.Contains(got, tt.want) || !strings.Contains(got, tt.drop) {
				t.Fatalf("log = %q, want it to contain %q and the error", got, tt.want)
			}
		})
	}
}
