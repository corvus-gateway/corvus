package history

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/traffic"
)

func writeDay(t *testing.T, dir, name string, gz bool, recs ...any) {
	t.Helper()
	var b strings.Builder
	for _, r := range recs {
		switch v := r.(type) {
		case string:
			b.WriteString(v)
		default:
			j, _ := json.Marshal(v)
			b.Write(j)
		}
		b.WriteByte('\n')
	}
	p := filepath.Join(dir, name)
	if !gz {
		if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(f)
	zw.Write([]byte(b.String()))
	zw.Close()
	f.Close()
}

func TestFindRequest(t *testing.T) {
	s := &Service{Dir: t.TempDir()}
	if err := os.MkdirAll(s.logDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 18, 23, 59, 0, 0, time.UTC)
	a, b, c := strings.Repeat("a1", 16), strings.Repeat("b2", 16), strings.Repeat("c3", 16)
	writeDay(t, s.logDir(), "access-2026-12-17.jsonl.gz", true,
		traffic.Record{H: "h", U: "/old", S: 403, RID: a})
	writeDay(t, s.logDir(), "access-2026-12-18.jsonl", false,
		"not json "+`"rid":"`+c+`"`,        // matching bytes, not a record: keep looking
		strings.Repeat("x", maxLogLine+10), // too long: skipped
		traffic.Record{H: "h", U: "/today", S: 403, RID: b, EXC: "a:1>autoban"},
		traffic.Record{H: "h", U: "/c", S: 200, RID: c})
	ctx := context.Background()

	r, err := s.FindRequest(ctx, b, day)
	if err != nil || r.U != "/today" || r.EXC != "a:1>autoban" {
		t.Fatalf("same day: %+v %v", r, err)
	}
	if r, err = s.FindRequest(ctx, a, day); err != nil || r.U != "/old" {
		t.Fatalf("day before, compressed: %+v %v", r, err)
	}
	if r, err = s.FindRequest(ctx, c, day); err != nil || r.U != "/c" {
		t.Fatalf("after a line that only looks like it: %+v %v", r, err)
	}
	if _, err = s.FindRequest(ctx, a, day.Add(72*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outside the days searched: %v", err)
	}
	if _, err = s.FindRequest(ctx, "nope", day); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not a request id: %v", err)
	}

	// the budget: an ended context stops the search
	done, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.FindRequest(done, b, day); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
	// one search at a time: a second one waits, within its own deadline
	findSlot <- struct{}{}
	short, cancel2 := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel2()
	_, err = s.FindRequest(short, b, day)
	<-findSlot
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("busy: %v", err)
	}
	// a file that is not gzip data is skipped
	writeDay(t, s.logDir(), "access-2026-12-19.jsonl.gz", false, traffic.Record{RID: b})
	if r, err = s.FindRequest(ctx, b, day); err != nil || r.U != "/today" {
		t.Fatalf("broken newer day: %+v %v", r, err)
	}
}
