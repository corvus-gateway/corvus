package traffic

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sbFile(written int64, epoch string, ok, ranges int, rejects string, errs int64) []byte {
	return []byte(fmt.Sprintf(`{"written":%d,"epoch":%q,"snapshot":"abc.bin","ok":%d,"ranges":%d,"rejects":{%s},"errors":%d}`,
		written, epoch, ok, ranges, rejects, errs))
}

// The status file of the stream workers: counts added up across readings, a new epoch
// (gateway restart) or a smaller count starts again from zero, a missing or old file
// makes the state stale after two readings.
func TestStreamBanStatus(t *testing.T) {
	c := New()
	if c.StreamBans().Polled {
		t.Fatal("polled before any reading")
	}
	now := time.Unix(1_800_000_000, 0)
	iv := 15 * time.Second
	if err := c.NoteStreamBans(sbFile(now.Unix(), "e1", 1, 3, `"7":2,"9":0`, 1), now, iv); err != nil {
		t.Fatal(err)
	}
	s := c.StreamBans()
	if !s.Polled || s.Stale || !s.OK || s.Ranges != 3 || s.Snapshot != "abc.bin" || s.Rejects[7] != 2 || s.Rejects[9] != 0 || s.Errors != 1 || !s.Written.Equal(now) {
		t.Fatalf("first: %+v", s)
	}
	if _, ok := s.Rejects[9]; !ok {
		t.Fatal("stream without refusals missing")
	}
	now = now.Add(iv)
	c.NoteStreamBans(sbFile(now.Unix(), "e1", 1, 3, `"7":5`, 1), now, iv)
	if s = c.StreamBans(); s.Rejects[7] != 5 || s.Errors != 1 {
		t.Fatalf("increment: %+v", s)
	}
	// gateway restarted: counts from zero again
	now = now.Add(iv)
	c.NoteStreamBans(sbFile(now.Unix(), "e2", 0, 3, `"7":1`, 2), now, iv)
	if s = c.StreamBans(); s.Rejects[7] != 6 || s.Errors != 3 || s.OK {
		t.Fatalf("epoch reset: %+v", s)
	}
	// a smaller count in the same epoch (shared memory evicted): also a reset
	now = now.Add(iv)
	c.NoteStreamBans(sbFile(now.Unix(), "e2", 1, 3, `"7":0`, 0), now, iv)
	if s = c.StreamBans(); s.Rejects[7] != 6 || s.Errors != 3 || !s.OK {
		t.Fatalf("smaller count: %+v", s)
	}
	// the copy is independent
	s.Rejects[7] = 100
	if c.StreamBans().Rejects[7] != 6 {
		t.Fatal("StreamBans returned the internal map")
	}

	// stale: one old reading is tolerated, the second makes it stale
	old := now
	now = now.Add(iv)
	c.NoteStreamBans(sbFile(old.Unix()-1, "e2", 1, 3, ``, 0), now, iv)
	if c.StreamBans().Stale {
		t.Fatal("stale after one missed reading")
	}
	now = now.Add(iv)
	if err := c.NoteStreamBans(nil, now, iv); err == nil {
		t.Fatal("missing file not reported")
	}
	if s = c.StreamBans(); !s.Stale || s.Rejects[7] != 6 {
		t.Fatalf("not stale after two: %+v", s)
	}
	now = now.Add(iv)
	c.NoteStreamBans(sbFile(now.Unix(), "e2", 1, 3, ``, 0), now, iv)
	if c.StreamBans().Stale {
		t.Fatal("still stale after a fresh reading")
	}
	for _, bad := range [][]byte{[]byte("{"), []byte(`{"written":0}`)} {
		if err := c.NoteStreamBans(bad, now, iv); err == nil {
			t.Fatalf("%s accepted", bad)
		}
	}
	// keys that are not stream ids are ignored
	c.NoteStreamBans(sbFile(now.Unix(), "e2", 1, 3, `"x":4,"8":-1`, 0), now, iv)
	if s = c.StreamBans(); len(s.Rejects) != 2 || s.Rejects[8] != 0 {
		t.Fatalf("bad keys: %+v", s.Rejects)
	}
}

func TestPollStreamBans(t *testing.T) {
	c := New()
	p := filepath.Join(t.TempDir(), "stream-bans-status.json")
	now := time.Now()
	if err := c.pollStreamBans(p, time.Minute, now); err == nil {
		t.Fatal("missing file")
	}
	if err := os.WriteFile(p, sbFile(now.Unix(), "e", 1, 2, `"1":3`, 0), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.pollStreamBans(p, time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if s := c.StreamBans(); s.Rejects[1] != 3 || !s.OK {
		t.Fatalf("%+v", s)
	}
	// the loop reads at once and stops with its context
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.PollStreamBans(ctx, p, time.Hour); close(done) }()
	cancel()
	<-done
}
