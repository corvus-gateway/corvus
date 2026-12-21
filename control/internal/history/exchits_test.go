package history

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"corvus/control/internal/store"
	"corvus/control/internal/traffic"
)

func excStore(t *testing.T, dir string) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "corvus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func saveException(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	var m store.Expression
	if err := json.Unmarshal([]byte(`{"groups":[[{"field":"http.path_normalized","operator":"under","value":["/search"]}]]}`), &m); err != nil {
		t.Fatal(err)
	}
	e := &store.SecurityException{Name: name, Reason: "test", Enabled: true, Scope: "all", Match: m, Skips: []string{"autoban"}}
	if err := st.SaveSecurityException(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	return e.ID
}

func hit(tc *traffic.Collector, id int64, at time.Time, n int) {
	for i := 0; i < n; i++ {
		tc.Add(&traffic.Record{T: float64(at.Unix()), H: "h", U: "/search", S: 200, IP: "198.51.100.1", EXC: "a:" + itoa(id) + ">autoban"})
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func countRows(t *testing.T, s *Service, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Hits are stored per exception and hour, survive a restart, and the stored hours are
// totals: flushing the same hour again replaces it.
func TestExceptionHitsPersist(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st := excStore(t, dir)
	a, b := saveException(t, st, "a"), saveException(t, st, "b")
	now := time.Now()
	tc := traffic.New()
	s := newService(t, filepath.Join(dir, "history"), st, tc)
	if since := s.ExceptionHitsSince(); since.After(time.Now()) || time.Since(since) > time.Minute {
		t.Fatalf("since: %v", since)
	}

	hit(tc, a, now, 3)
	hit(tc, a, now.Add(-2*time.Hour), 2)
	hit(tc, b, now.Add(-time.Hour), 1)
	s.flush(ctx, now)
	if n := countRows(t, s, `SELECT count(*) FROM exception_hits`); n != 3 {
		t.Fatalf("rows: %d", n)
	}
	hit(tc, a, now, 4) // same hour again: the row is replaced, not added
	s.flush(ctx, now)
	s.flush(ctx, now) // nothing new
	if n := countRows(t, s, `SELECT count(*) FROM exception_hits`); n != 3 {
		t.Fatalf("rows after the second flush: %d", n)
	}
	if n := countRows(t, s, `SELECT n FROM exception_hits WHERE exception_id = ? ORDER BY ts DESC LIMIT 1`, a); n != 7 {
		t.Fatalf("current hour of a: %d", n)
	}
	hit(tc, b, now, 5) // not flushed: the series reads it from the collector
	series, last, err := s.ExceptionSeries(ctx, b, now)
	if err != nil || len(series) != ExceptionSeriesDays*24 || last == nil {
		t.Fatalf("series: %d %v %v", len(series), last, err)
	}
	n := len(series)
	if series[n-1].N != 5 || series[n-2].N != 1 || series[n-1].T != now.Unix()-now.Unix()%3600 || series[n-1].T-series[0].T != int64(n-1)*3600 {
		t.Fatalf("series of b: %+v", series[n-3:])
	}
	s.flush(ctx, now)
	since := s.ExceptionHitsSince()
	s.db.Close()

	// restart
	tc2 := traffic.New()
	s2 := newService(t, filepath.Join(dir, "history"), st, tc2)
	defer s2.db.Close()
	s2.Restore(ctx, now)
	hits := tc2.ExceptionHits(now)
	if hits[a].Hits24h != 9 || hits[b].Hits24h != 6 || hits[a].Last == nil || hits[a].Last.Unix() != now.Unix() {
		t.Fatalf("restored: %+v", hits)
	}
	if !s2.ExceptionHitsSince().Equal(since) {
		t.Fatalf("since changed over a restart: %v, was %v", s2.ExceptionHitsSince(), since)
	}
	hit(tc2, a, now, 1)
	s2.flush(ctx, now)
	if n := countRows(t, s2, `SELECT n FROM exception_hits WHERE exception_id = ? ORDER BY ts DESC LIMIT 1`, a); n != 8 {
		t.Fatalf("current hour of a after the restart: %d", n)
	}
	if series, _, _ := s2.ExceptionSeries(ctx, 424242, now); len(series) != ExceptionSeriesDays*24 || series[len(series)-1].N != 0 {
		t.Fatalf("series of an exception without hits: %+v", series[len(series)-1])
	}
}

// Hours older than the statistics retention are removed; the last hit time is kept, so
// "last matched" and the stale state outlive the retention.
func TestExceptionHitsRetention(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st := excStore(t, dir)
	a := saveException(t, st, "a")
	set := DefaultSettings()
	set.StatsDays = 7
	raw, _ := json.Marshal(set)
	if err := st.SetMeta(ctx, "retention", string(raw)); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tc := traffic.New()
	s := newService(t, filepath.Join(dir, "history"), st, tc)
	defer s.db.Close()
	h0 := now.Unix() - now.Unix()%3600
	for _, days := range []int64{0, 3, 8, 40} {
		if _, err := s.db.Exec(`INSERT INTO exception_hits(exception_id, ts, n) VALUES (?,?,?)`, a, h0-days*86400, 10+days); err != nil {
			t.Fatal(err)
		}
	}
	old := float64(now.Add(-40 * 24 * time.Hour).Unix())
	if _, err := s.db.Exec(`INSERT INTO exception_seen(exception_id, last) VALUES (?,?)`, a, old); err != nil {
		t.Fatal(err)
	}
	s.cleanup(ctx, now)
	if n := countRows(t, s, `SELECT count(*) FROM exception_hits`); n != 2 {
		t.Fatalf("rows after the cleanup: %d", n)
	}
	if n := countRows(t, s, `SELECT count(*) FROM exception_seen`); n != 1 {
		t.Fatalf("last hit time removed: %d", n)
	}
	series, _, err := s.ExceptionSeries(ctx, a, now)
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, p := range series {
		sum += p.N
	}
	if sum != 10+13 {
		t.Fatalf("7-day series: %d", sum)
	}
	// a restart reads the old last hit time back
	tc2 := traffic.New()
	s.Collector = tc2
	s.Restore(ctx, now)
	if h := tc2.ExceptionHits(now)[a]; h.Last == nil || h.Last.Unix() != int64(old) || h.Hits24h != 10 {
		t.Fatalf("restored: %+v", h)
	}
	// a newer last hit replaces the stored one, an older one does not
	hit(tc2, a, now, 1)
	s.flush(ctx, now)
	if _, err := s.db.Exec(`INSERT INTO exception_seen(exception_id, last) VALUES (?, 5) ON CONFLICT(exception_id) DO UPDATE SET last = max(last, excluded.last)`, a); err != nil {
		t.Fatal(err)
	}
	var last float64
	if err := s.db.QueryRow(`SELECT last FROM exception_seen WHERE exception_id = ?`, a).Scan(&last); err != nil || int64(last) != now.Unix() {
		t.Fatalf("last: %v %v", last, err)
	}
}

// Counters of a deleted exception are removed at once (ForgetException) and, for hits
// that arrive after it, by the cleanup. Counters of existing exceptions stay.
func TestExceptionHitsDeleted(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st := excStore(t, dir)
	a, b := saveException(t, st, "a"), saveException(t, st, "b")
	now := time.Now()
	tc := traffic.New()
	s := newService(t, filepath.Join(dir, "history"), st, tc)
	defer s.db.Close()
	hit(tc, a, now, 2)
	hit(tc, b, now, 3)
	s.flush(ctx, now)

	if err := st.DeleteSecurityException(ctx, a); err != nil {
		t.Fatal(err)
	}
	s.ForgetException(ctx, a)
	if n := countRows(t, s, `SELECT count(*) FROM exception_hits WHERE exception_id = ?`, a) + countRows(t, s, `SELECT count(*) FROM exception_seen WHERE exception_id = ?`, a); n != 0 {
		t.Fatalf("rows of the deleted exception: %d", n)
	}
	if _, ok := tc.ExceptionHits(now)[a]; ok {
		t.Fatal("deleted exception still in the collector")
	}

	// a request that was on its way, and an id that never existed
	hit(tc, a, now, 1)
	hit(tc, 9999, now, 1)
	s.flush(ctx, now)
	if n := countRows(t, s, `SELECT count(*) FROM exception_hits WHERE exception_id IN (?, 9999)`, a); n != 2 {
		t.Fatalf("late rows: %d", n)
	}
	s.cleanup(ctx, now)
	if n := countRows(t, s, `SELECT count(*) FROM exception_hits WHERE exception_id IN (?, 9999)`, a) + countRows(t, s, `SELECT count(*) FROM exception_seen WHERE exception_id IN (?, 9999)`, a); n != 0 {
		t.Fatalf("rows after the cleanup: %d", n)
	}
	hits := tc.ExceptionHits(now)
	if len(hits) != 1 || hits[b].Hits24h != 3 {
		t.Fatalf("collector after the cleanup: %+v", hits)
	}
	if n := countRows(t, s, `SELECT n FROM exception_hits WHERE exception_id = ?`, b); n != 3 {
		t.Fatalf("existing exception lost its rows: %d", n)
	}
}

// The table has a hard cap: the oldest hours go first.
func TestExceptionHitsRowCap(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st := excStore(t, dir)
	a := saveException(t, st, "a")
	s := newService(t, filepath.Join(dir, "history"), st, traffic.New())
	defer s.db.Close()
	now := time.Now()
	h0 := now.Unix() - now.Unix()%3600
	for i := int64(0); i < 10; i++ {
		if _, err := s.db.Exec(`INSERT INTO exception_hits(exception_id, ts, n) VALUES (?,?,1)`, a, h0-i*3600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, capExceptionHits, 4); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, `SELECT count(*) FROM exception_hits`); n != 5 {
		t.Fatalf("rows after the cap: %d", n)
	}
	if n := countRows(t, s, `SELECT min(ts) FROM exception_hits`); n != h0-4*3600 {
		t.Fatalf("oldest kept: %d", n-h0)
	}
}

// The start of counting is kept in the database; a value from the future is not trusted.
func TestExceptionHitsSince(t *testing.T) {
	dir := t.TempDir()
	st := excStore(t, dir)
	s := newService(t, filepath.Join(dir, "history"), st, traffic.New())
	old := time.Now().Add(-45 * 24 * time.Hour).Unix()
	if _, err := s.db.Exec(`UPDATE history_meta SET v = ? WHERE k = 'exception_hits_since'`, itoa(old)); err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	s2 := newService(t, filepath.Join(dir, "history"), st, traffic.New())
	if got := s2.ExceptionHitsSince().Unix(); got != old {
		t.Fatalf("since: %d, want %d", got, old)
	}
	if _, err := s2.db.Exec(`UPDATE history_meta SET v = ? WHERE k = 'exception_hits_since'`, itoa(time.Now().Add(time.Hour).Unix())); err != nil {
		t.Fatal(err)
	}
	s2.db.Close()
	s3 := newService(t, filepath.Join(dir, "history"), st, traffic.New())
	defer s3.db.Close()
	if got := s3.ExceptionHitsSince(); time.Since(got) > time.Minute || got.After(time.Now()) {
		t.Fatalf("since from the future: %v", got)
	}
}
