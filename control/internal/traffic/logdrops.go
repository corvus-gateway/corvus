package traffic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Access log records the gateway could not deliver (gateway/lua/corvus/accesslog.lua):
// corvus-control was not listening or could not keep up, or the gateway had no timer
// left to send them. Their requests were served (or refused) as usual, but the events in
// them (exploit detections, rule matches, sign-in failures) never reached the collector,
// so the automatic bans and the alerts did not count them. The gateway counts them in
// shared memory; PollLogDrops reads that count, and this keeps the increments per minute
// for the console, /metrics and the log_dropped alert.

// logDropMinutes is how far back GatewayLogDrops can look.
const logDropMinutes = 60

type logDrops struct {
	mu      sync.Mutex
	epoch   string // gateway shared-memory epoch of last
	last    int64  // gateway count at the last poll
	seen    bool   // last and epoch are set
	total   int64  // records dropped since corvus-control started
	minutes [logDropMinutes]struct {
		min int64 // unix minute
		n   int64
	}
}

// NoteGatewayLogDrops takes the gateway's count of dropped records (since its shared
// memory was created, identified by epoch) and adds what is new since the last call.
// A new epoch (the gateway restarted) or a smaller count starts again from zero, so the
// whole count is new; so is the whole count at the first call, which includes records
// dropped while corvus-control was starting (or restarting, with the gateway running on).
func (c *Collector) NoteGatewayLogDrops(epoch string, count int64, now time.Time) int64 {
	d := &c.drops
	d.mu.Lock()
	defer d.mu.Unlock()
	if count < 0 {
		count = 0
	}
	var delta int64
	switch {
	case !d.seen || epoch != d.epoch || count < d.last:
		delta = count
	default:
		delta = count - d.last
	}
	d.epoch, d.last, d.seen = epoch, count, true
	if delta <= 0 {
		return 0
	}
	d.total += delta
	m := now.Unix() / 60
	slot := &d.minutes[m%logDropMinutes]
	if slot.min != m {
		slot.min, slot.n = m, 0
	}
	slot.n += delta
	return delta
}

// GatewayLogDrops returns the records the gateway dropped in the last window (at most an
// hour, whole minutes) and since corvus-control started.
func (c *Collector) GatewayLogDrops(window time.Duration, now time.Time) (recent, total int64) {
	d := &c.drops
	d.mu.Lock()
	defer d.mu.Unlock()
	mins := int64(window / time.Minute)
	if mins < 1 {
		mins = 1
	}
	if mins > logDropMinutes {
		mins = logDropMinutes
	}
	cur := now.Unix() / 60
	for _, s := range d.minutes {
		if s.n > 0 && s.min > cur-mins && s.min <= cur {
			recent += s.n
		}
	}
	return recent, d.total
}

// LogDropsPollInterval is how often PollLogDrops asks the gateway.
const LogDropsPollInterval = 15 * time.Second

// PollLogDrops reads the gateway's dropped-record count (status port /log-drops, which
// requires the status key) every interval until ctx ends. A gateway that is down or
// older (no such endpoint) is skipped quietly.
func (c *Collector) PollLogDrops(ctx context.Context, url, statusKey string, interval time.Duration) {
	client := &http.Client{Timeout: 3 * time.Second}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := c.pollLogDrops(ctx, client, url, statusKey, time.Now()); err != nil {
			slog.Debug("gateway log drop count", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *Collector) pollLogDrops(ctx context.Context, client *http.Client, url, statusKey string, now time.Time) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Corvus-Status-Key", statusKey)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gateway answered %d", resp.StatusCode)
	}
	var out struct {
		Dropped int64  `json:"dropped"`
		Epoch   string `json:"epoch"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil {
		return err
	}
	if n := c.NoteGatewayLogDrops(out.Epoch, out.Dropped, now); n > 0 {
		slog.Warn("the gateway dropped access log records: their security events were not counted (automatic bans, alerts)",
			"records", n)
	}
	return nil
}
