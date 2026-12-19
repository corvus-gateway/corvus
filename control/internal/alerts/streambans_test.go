package alerts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
)

// stream_bans_snapshot: streams that apply the bans while the stream workers report a
// missing or damaged ban list, or stopped reporting. Quiet without such streams and
// before corvus-control looked for the status file.
func TestStreamBansSnapshotAlert(t *testing.T) {
	e, tc, h, _ := setup(t)
	ctx := context.Background()
	now := time.Now()
	status := func(ok int, at time.Time) []byte {
		return []byte(fmt.Sprintf(`{"written":%d,"epoch":"e","snapshot":"x.bin","ok":%d,"ranges":1,"rejects":{},"errors":0}`, at.Unix(), ok))
	}
	// not polled yet: quiet even with a stream
	st := &store.Stream{IncomingPort: 2222, TCP: true, ForwardHost: "ssh", ForwardPort: 22, Enabled: true, IgnoreBans: true}
	if err := e.Store.SaveStream(ctx, st); err != nil {
		t.Fatal(err)
	}
	evalWait(e, ctx, now)
	tc.NoteStreamBans(status(0, now), now, 15*time.Second)
	// only a stream that ignores the bans: quiet
	evalWait(e, ctx, now)
	if h.n() != 0 {
		t.Fatalf("alert without streams applying bans: %d", h.n())
	}
	st.IgnoreBans = false
	if err := e.Store.SaveStream(ctx, st); err != nil {
		t.Fatal(err)
	}
	evalWait(e, ctx, now)
	if h.n() != 1 {
		t.Fatalf("want one alert, got %d", h.n())
	}
	att := h.msgs[0]["attachments"].([]any)[0].(map[string]any)
	if !strings.Contains(att["title"].(string), "Stream IP bans not applied") || !strings.Contains(att["text"].(string), "1 stream(s)") {
		t.Fatalf("payload: %v", att)
	}
	if act := e.Active(); len(act) != 1 || act[0].Rule != "stream_bans_snapshot" {
		t.Fatalf("active: %+v", act)
	}

	// healthy: no finding; stale after two missed readings: the other text
	e2, tc2, h2, _ := setup(t)
	if err := e2.Store.SaveStream(ctx, &store.Stream{IncomingPort: 2222, TCP: true, ForwardHost: "ssh", ForwardPort: 22, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	tc2.NoteStreamBans(status(1, now), now, 15*time.Second)
	evalWait(e2, ctx, now)
	if h2.n() != 0 {
		t.Fatalf("alert while healthy: %d", h2.n())
	}
	tc2.NoteStreamBans(nil, now.Add(15*time.Second), 15*time.Second)
	evalWait(e2, ctx, now.Add(15*time.Second))
	if h2.n() != 0 {
		t.Fatal("alert after one missed reading")
	}
	tc2.NoteStreamBans(nil, now.Add(30*time.Second), 15*time.Second)
	evalWait(e2, ctx, now.Add(30*time.Second))
	if h2.n() != 1 {
		t.Fatalf("want a stale alert, got %d", h2.n())
	}
	att = h2.msgs[0]["attachments"].([]any)[0].(map[string]any)
	if !strings.Contains(att["text"].(string), "stopped updating") {
		t.Fatalf("stale text: %v", att)
	}
	if link("https://c.example", "stream_bans_snapshot") != "https://c.example/streams" {
		t.Fatal("link")
	}
}

// corvus-control could not write the ban list file: the workers report the (outdated)
// file they have as current, so only the write failure tells.
func TestStreamBansWriteFailureAlert(t *testing.T) {
	e, tc, h, _ := setup(t)
	ctx := context.Background()
	now := time.Now()
	if err := e.Store.SaveStream(ctx, &store.Stream{IncomingPort: 2222, TCP: true, ForwardHost: "ssh", ForwardPort: 22, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	tc.NoteStreamBans([]byte(fmt.Sprintf(`{"written":%d,"epoch":"e","snapshot":"x.bin","ok":1,"ranges":1,"rejects":{},"errors":0}`, now.Unix())), now, 15*time.Second)
	tc.NoteStreamBanWrite(errors.New("permission denied"))
	evalWait(e, ctx, now)
	if h.n() != 1 {
		t.Fatalf("want one alert, got %d", h.n())
	}
	att := h.msgs[0]["attachments"].([]any)[0].(map[string]any)
	if !strings.Contains(att["text"].(string), "cannot write the ban list file") {
		t.Fatalf("text: %v", att)
	}
}
