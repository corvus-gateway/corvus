package history

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"
	"time"

	"corvus/control/internal/traffic"
)

// Security exception hits (ADR-010 M2).
//
//	exception_hits  (exception_id, ts, n)  requests that used the exception in the hour
//	                                       starting at ts; kept as long as the statistics
//	                                       (stats_days) and at most maxExceptionHitRows rows
//	exception_seen  (exception_id, last)   time of the last hit; one row per exception, kept
//	                                       until the exception is deleted
//	history_meta    (k, v)                 "exception_hits_since": when counting began
//
// The collector counts (traffic.Collector.ExceptionHits, the last 24 hours in memory);
// flush stores the hours that changed, Restore loads the last 24 hours back. Rows of
// exceptions that no longer exist are removed when one is deleted (ForgetException) and
// by the hourly cleanup.

// maxExceptionHitRows is the hard cap of exception_hits (the oldest hours go first).
const maxExceptionHitRows = 1000000

// ExceptionSeriesDays is the span of ExceptionSeries.
const ExceptionSeriesDays = 7

// StaleAfter is how long an exception goes unused before it is reported as stale.
const StaleAfter = 30 * 24 * time.Hour

// capExceptionHits removes the hours older than the hour of the row at the given offset
// from the newest (hours of that hour stay, so the table may exceed the cap by one hour
// of every exception).
const capExceptionHits = `DELETE FROM exception_hits WHERE ts < (SELECT ts FROM exception_hits ORDER BY ts DESC LIMIT 1 OFFSET ?)`

var exceptionSchema = []string{
	`CREATE TABLE IF NOT EXISTS exception_hits (exception_id INTEGER NOT NULL, ts INTEGER NOT NULL, n INTEGER NOT NULL,
		PRIMARY KEY (exception_id, ts)) WITHOUT ROWID`,
	`CREATE INDEX IF NOT EXISTS exception_hits_ts ON exception_hits(ts)`,
	`CREATE TABLE IF NOT EXISTS exception_seen (exception_id INTEGER PRIMARY KEY, last REAL NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS history_meta (k TEXT PRIMARY KEY, v TEXT NOT NULL)`,
}

// initExceptionHits records when counting began (once) and reads it back.
func (s *Service) initExceptionHits(ctx context.Context, db *sql.DB, now time.Time) error {
	if _, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO history_meta(k, v) VALUES ('exception_hits_since', ?)`, strconv.FormatInt(now.Unix(), 10)); err != nil {
		return err
	}
	var v string
	if err := db.QueryRowContext(ctx, `SELECT v FROM history_meta WHERE k = 'exception_hits_since'`).Scan(&v); err != nil {
		return err
	}
	since, _ := strconv.ParseInt(v, 10, 64)
	if since <= 0 || since > now.Unix() {
		since = now.Unix() // unreadable or in the future (clock set back): count from now
	}
	s.excSince.Store(since)
	return nil
}

// ExceptionHitsSince is when exception hits began to be counted on this installation: a
// "no hits" before it says nothing.
func (s *Service) ExceptionHitsSince() time.Time {
	return time.Unix(s.excSince.Load(), 0).UTC()
}

// restoreExceptionHits loads the last 24 hours and the last hit times into the collector.
func (s *Service) restoreExceptionHits(ctx context.Context, now time.Time) int {
	var hours []traffic.ExceptionHour
	if rs, err := s.db.QueryContext(ctx, `SELECT exception_id, ts, n FROM exception_hits WHERE ts > ?`, now.Unix()-24*3600); err == nil {
		for rs.Next() {
			var h traffic.ExceptionHour
			if rs.Scan(&h.ID, &h.Start, &h.N) == nil {
				hours = append(hours, h)
			}
		}
		rs.Close()
	}
	last := map[int64]float64{}
	if rs, err := s.db.QueryContext(ctx, `SELECT exception_id, last FROM exception_seen`); err == nil {
		for rs.Next() {
			var id int64
			var t float64
			if rs.Scan(&id, &t) == nil {
				last[id] = t
			}
		}
		rs.Close()
	}
	s.Collector.RestoreExceptionHits(hours, last, now)
	return len(hours)
}

// flushExceptionHits stores the hours and last hit times that changed since the last
// flush, inside the flush transaction. It returns the new watermark.
func (s *Service) flushExceptionHits(ctx context.Context, tx *sql.Tx) (int64, error) {
	hours, last, seq := s.Collector.ExceptionHitsAfter(s.excSeq)
	for _, h := range hours {
		if _, err := tx.ExecContext(ctx, `INSERT INTO exception_hits(exception_id, ts, n) VALUES (?,?,?)
			ON CONFLICT(exception_id, ts) DO UPDATE SET n = excluded.n`, h.ID, h.Start, h.N); err != nil {
			return 0, err
		}
	}
	for id, t := range last {
		if _, err := tx.ExecContext(ctx, `INSERT INTO exception_seen(exception_id, last) VALUES (?,?)
			ON CONFLICT(exception_id) DO UPDATE SET last = max(last, excluded.last)`, id, t); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// cleanupExceptionHits applies the retention and the row cap, and removes the counters
// of exceptions that no longer exist. Caller holds s.mu.
func (s *Service) cleanupExceptionHits(ctx context.Context, statsCut int64) {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM exception_hits WHERE ts < ?`, statsCut)
	_, _ = s.db.ExecContext(ctx, capExceptionHits, maxExceptionHitRows)
	list, err := s.Store.ListSecurityExceptions(ctx)
	if err != nil {
		return // keep everything rather than drop the counters of exceptions that exist
	}
	exists := make(map[int64]bool, len(list))
	for _, e := range list {
		exists[e.ID] = true
	}
	s.Collector.KeepExceptions(func(id int64) bool { return exists[id] })
	for _, table := range []string{"exception_hits", "exception_seen"} {
		var gone []int64
		if rs, err := s.db.QueryContext(ctx, `SELECT DISTINCT exception_id FROM `+table); err == nil {
			for rs.Next() {
				var id int64
				if rs.Scan(&id) == nil && !exists[id] {
					gone = append(gone, id)
				}
			}
			rs.Close()
		}
		for _, id := range gone {
			_, _ = s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE exception_id = ?`, id)
		}
	}
}

// ForgetException removes the counters of a deleted exception. A request of the deleted
// exception that is still on its way is counted again and removed by the next cleanup.
func (s *Service) ForgetException(ctx context.Context, id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Collector.ForgetException(id)
	for _, table := range []string{"exception_hits", "exception_seen"} {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE exception_id = ?`, id); err != nil {
			slog.Warn("remove security exception counters", "id", id, "err", err)
		}
	}
}

// ExceptionPoint is one hour of ExceptionSeries.
type ExceptionPoint struct {
	T int64 `json:"t"` // start of the hour, Unix seconds
	N int64 `json:"n"`
}

// ExceptionSeries returns the hits of an exception per hour for the last
// ExceptionSeriesDays days, oldest first, every hour present (the last one is the
// current, unfinished hour), and the time of its last hit. The last 24 hours come from
// the collector, so hits not stored yet are included.
func (s *Service) ExceptionSeries(ctx context.Context, id int64, now time.Time) ([]ExceptionPoint, *time.Time, error) {
	const hours = ExceptionSeriesDays * 24
	end := now.Unix() - now.Unix()%3600
	first := end - (hours-1)*3600
	out := make([]ExceptionPoint, hours)
	for i := range out {
		out[i].T = first + int64(i)*3600
	}
	rs, err := s.db.QueryContext(ctx, `SELECT ts, n FROM exception_hits WHERE exception_id = ? AND ts >= ?`, id, first)
	if err != nil {
		return nil, nil, err
	}
	for rs.Next() {
		var ts, n int64
		if rs.Scan(&ts, &n) == nil && ts >= first && ts <= end && ts%3600 == 0 {
			out[(ts-first)/3600].N = n
		}
	}
	if err := rs.Err(); err != nil {
		rs.Close()
		return nil, nil, err
	}
	rs.Close()
	live, last := s.Collector.ExceptionHours(id, now)
	for ts, n := range live {
		if ts >= first && ts <= end && n > out[(ts-first)/3600].N {
			out[(ts-first)/3600].N = n
		}
	}
	return out, last, nil
}
