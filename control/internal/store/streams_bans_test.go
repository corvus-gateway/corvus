package store

import (
	"context"
	"testing"
	"time"
)

// ignore_bans (0043): existing streams apply the bans (0); the flag round-trips (SQLite,
// and PostgreSQL with CORVUS_TEST_PG_URL).
func TestStreamIgnoreBans(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	var n int
	if err := s.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = '0043_stream_ignore_bans'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("migration not applied: %d %v", n, err)
	}
	// a row written without the new column (as before the migration)
	t0 := time.Now()
	if _, err := s.q.ExecContext(ctx, `INSERT INTO streams(incoming_port, tcp_forwarding, udp_forwarding, forward_host, forward_port, enabled, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?)`, 22, 1, 0, "ssh", 22, 1, t0, t0); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListStreams(ctx)
	if err != nil || len(list) != 1 || list[0].IgnoreBans {
		t.Fatalf("default: %+v %v", list, err)
	}
	st := &list[0]
	st.IgnoreBans = true
	if err := s.SaveStream(ctx, st); err != nil {
		t.Fatal(err)
	}
	if got, err := s.StreamByID(ctx, st.ID); err != nil || !got.IgnoreBans {
		t.Fatalf("update: %+v %v", got, err)
	}
	st2 := &Stream{IncomingPort: 23, TCP: true, ForwardHost: "ssh", ForwardPort: 22, Enabled: true, IgnoreBans: true}
	if err := s.SaveStream(ctx, st2); err != nil {
		t.Fatal(err)
	}
	if got, err := s.StreamByID(ctx, st2.ID); err != nil || !got.IgnoreBans {
		t.Fatalf("insert: %+v %v", got, err)
	}
	st2.IgnoreBans = false
	if err := s.SaveStream(ctx, st2); err != nil {
		t.Fatal(err)
	}
	if got, err := s.StreamByID(ctx, st2.ID); err != nil || got.IgnoreBans {
		t.Fatalf("back on: %+v %v", got, err)
	}
}
