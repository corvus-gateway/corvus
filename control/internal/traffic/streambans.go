package traffic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"
)

// Ban enforcement on TCP/UDP streams (gateway/lua/corvus/stream.lua): the stream workers
// count the connections they refused per stream in their own shared memory, which the
// http status port cannot read (the subsystems' shared dicts are separate). One worker
// writes the counts and the state of the ban list every 5 seconds to a status file:
//
//	{"written": unix, "epoch": "...", "snapshot": "<sha>.bin", "ok": 1, "ranges": n,
//	 "rejects": {"<stream id>": n}, "errors": n}
//
// PollStreamBans reads it. The counts start again from zero when the gateway restarts
// (a new epoch): the totals here are kept since corvus-control started, like the
// dropped access log records. The first reading counts everything the file holds, so
// after corvus-control adopts a gateway that kept running (a crash, an update of
// corvus-control alone) the totals also include refusals since that gateway started.

// StreamBansPollInterval is how often PollStreamBans reads the status file.
const StreamBansPollInterval = 15 * time.Second

// streamBansStaleAfter: polls in a row without a fresh status file before the state is
// reported stale.
const streamBansStaleAfter = 2

// StreamBanStatus is the ban enforcement on streams as last read.
type StreamBanStatus struct {
	Polled   bool            `json:"polled"` // the status file was looked for at least once
	Stale    bool            `json:"stale"`  // no fresh status file for streamBansStaleAfter polls
	OK       bool            `json:"ok"`     // every stream worker has the current ban list
	Snapshot string          `json:"snapshot,omitempty"`
	Ranges   int             `json:"ranges"`
	Written  time.Time       `json:"written,omitempty"`
	Rejects  map[int64]int64 `json:"rejects"` // refused connections per stream since corvus-control started
	Errors   int64           `json:"errors"`  // checks that failed (the connection was allowed)
	// WriteError: corvus-control could not write the ban list file (run/bans) the last
	// time it tried; the workers keep using an outdated list ("" = written).
	WriteError string          `json:"write_error,omitempty"`
	gateway    map[int64]int64 // the gateway's counts at the last poll
	gwErrors   int64
}

type streamBans struct {
	mu     sync.Mutex
	st     StreamBanStatus
	epoch  string
	seen   bool
	misses int
}

type streamBanFile struct {
	Written  int64            `json:"written"`
	Epoch    string           `json:"epoch"`
	Snapshot string           `json:"snapshot"`
	OK       int              `json:"ok"`
	Ranges   int              `json:"ranges"`
	Rejects  map[string]int64 `json:"rejects"`
	Errors   int64            `json:"errors"`
}

// NoteStreamBans takes one reading of the status file (data nil: the file is missing or
// unreadable) at now; interval is the poll interval (a file older than that is not fresh).
func (c *Collector) NoteStreamBans(data []byte, now time.Time, interval time.Duration) error {
	b := &c.streamBans
	b.mu.Lock()
	defer b.mu.Unlock()
	b.st.Polled = true
	if b.st.Rejects == nil {
		b.st.Rejects = map[int64]int64{}
	}
	var f streamBanFile
	var err error
	if data == nil {
		err = errors.New("no status file")
	} else if err = json.Unmarshal(data, &f); err == nil && f.Written <= 0 {
		err = errors.New("status file without a time")
	}
	written := time.Unix(f.Written, 0)
	if err != nil || now.Sub(written) > interval {
		b.misses++
		b.st.Stale = b.misses >= streamBansStaleAfter
		if err != nil {
			return err
		}
	} else {
		b.misses = 0
		b.st.Stale = false
	}
	restarted := !b.seen || f.Epoch != b.epoch
	for k, n := range f.Rejects {
		id, perr := strconv.ParseInt(k, 10, 64)
		if perr != nil || n < 0 {
			continue
		}
		last := b.st.gateway[id]
		delta := n - last
		if restarted || n < last {
			delta = n
		}
		if delta > 0 {
			b.st.Rejects[id] += delta
		} else if _, ok := b.st.Rejects[id]; !ok {
			b.st.Rejects[id] = 0
		}
	}
	gw := make(map[int64]int64, len(f.Rejects))
	for k, n := range f.Rejects {
		if id, perr := strconv.ParseInt(k, 10, 64); perr == nil {
			gw[id] = n
		}
	}
	ed := f.Errors - b.st.gwErrors
	if restarted || f.Errors < b.st.gwErrors {
		ed = f.Errors
	}
	if ed > 0 {
		b.st.Errors += ed
	}
	b.st.gateway, b.st.gwErrors = gw, f.Errors
	b.epoch, b.seen = f.Epoch, true
	b.st.OK, b.st.Snapshot, b.st.Ranges, b.st.Written = f.OK == 1, f.Snapshot, f.Ranges, written
	return nil
}

// StreamBans returns the last reading (a copy).
func (c *Collector) StreamBans() StreamBanStatus {
	b := &c.streamBans
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.st
	out.Rejects = make(map[int64]int64, len(b.st.Rejects))
	for k, v := range b.st.Rejects {
		out.Rejects[k] = v
	}
	out.gateway = nil
	return out
}

// NoteStreamBanWrite records the outcome of corvus-control's last attempt to write the
// stream ban list file (autoban/snapshot.go): err nil = written or already current. A
// failed write leaves the workers on the previous list while their status file still
// reports it as current, so only this tells the list is outdated.
func (c *Collector) NoteStreamBanWrite(err error) {
	b := &c.streamBans
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil {
		b.st.WriteError = err.Error()
	} else {
		b.st.WriteError = ""
	}
}

// Healthy reports whether streams refuse banned clients with the current ban
// list: the workers report the current file, their report is fresh, and corvus-control
// wrote the latest list.
func (s StreamBanStatus) Healthy() bool { return s.OK && !s.Stale && s.WriteError == "" }

// PollStreamBans reads the stream ban status file every interval until ctx ends.
func (c *Collector) PollStreamBans(ctx context.Context, path string, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := c.pollStreamBans(path, interval, time.Now()); err != nil {
			slog.Debug("stream ban status", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *Collector) pollStreamBans(path string, interval time.Duration, now time.Time) error {
	var data []byte
	if f, err := os.Open(path); err == nil {
		data, err = io.ReadAll(io.LimitReader(f, 1<<20))
		f.Close()
		if err != nil {
			data = nil
		}
	}
	return c.NoteStreamBans(data, now, interval)
}
