package autoban

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// StatusKeyHeader carries the per-start key (CORVUS_STATUS_KEY) the gateway requires
// on its internal status endpoints (/bans, /bad-behaviour, /under-attack), so they are
// not reachable through a proxied target that points at the loopback status port.
const StatusKeyHeader = "X-Corvus-Status-Key"

// MaxPushBytes is the largest body the gateway accepts on its status port for /bans
// (client_max_body_size in nginx.conf). An entry takes up to about 35 bytes of JSON (an
// IPv6 /64 with an expiry), so this holds MaxBanEntries with room to spare.
const MaxPushBytes = 12 << 20

// MaxBanEntries is the most bans pushed to the gateway. Its ban store (lua_shared_dict
// corvus_bans in nginx.conf) holds them with room for its own bad-behaviour bans; a
// longer list would make the store push out bans at random. Beyond it, manual bans and
// then the newest bans are pushed (see Service.sync) and the rest are reported.
var MaxBanEntries = 250000

// FailureWarnAfter consecutive failed pushes are logged as a warning (single failures
// happen while the gateway restarts and are logged at debug level only).
const FailureWarnAfter = 3

// failureRewarn repeats the warning while pushes keep failing.
const failureRewarn = time.Hour

// PushStatus describes the synchronisation of a list corvus-control pushes to the
// gateway (ban list, under-attack activations).
type PushStatus struct {
	LastSuccess         *time.Time `json:"last_success,omitempty"`
	LastAttempt         *time.Time `json:"last_attempt,omitempty"`
	LastError           string     `json:"last_error,omitempty"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	Bytes               int        `json:"bytes"`             // size of the last payload sent
	Entries             int        `json:"entries"`           // entries in the last payload sent
	Omitted             int        `json:"omitted,omitempty"` // entries left out of the last payload (over the gateway's capacity)
}

// PushTracker records the outcome of pushes and logs a warning when they keep failing
// (and once when they work again), so a gateway that stopped enforcing bans is noticed.
type PushTracker struct {
	Name string // e.g. "ban list"

	mu           sync.Mutex
	st           PushStatus
	warnedAt     time.Time
	omitWarnedAt time.Time
}

// Record notes a push attempt of a payload with the given size and entry count.
func (p *PushTracker) Record(now time.Time, bytes, entries int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := now
	p.st.LastAttempt = &t
	p.st.Bytes, p.st.Entries = bytes, entries
	if err == nil {
		if p.st.ConsecutiveFailures >= FailureWarnAfter {
			slog.Info("gateway "+p.Name+" push works again", "failures", p.st.ConsecutiveFailures)
		}
		p.st.LastSuccess = &t
		p.st.LastError = ""
		p.st.ConsecutiveFailures = 0
		p.warnedAt = time.Time{}
		return
	}
	p.st.ConsecutiveFailures++
	p.st.LastError = err.Error()
	if p.st.ConsecutiveFailures < FailureWarnAfter {
		slog.Debug("gateway "+p.Name+" push failed", "err", err)
		return
	}
	if p.warnedAt.IsZero() || now.Sub(p.warnedAt) >= failureRewarn {
		p.warnedAt = now
		var since any = "never"
		if p.st.LastSuccess != nil {
			since = p.st.LastSuccess.Format(time.RFC3339)
		}
		slog.Warn("gateway "+p.Name+" push keeps failing: the gateway is not up to date",
			"failures", p.st.ConsecutiveFailures, "last_success", since, "err", err)
	}
}

// NoteOmitted records how many entries the last payload left out because the gateway
// cannot hold them, with a warning (repeated at most hourly while it lasts).
func (p *PushTracker) NoteOmitted(now time.Time, n, limit int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	was := p.st.Omitted
	p.st.Omitted = n
	if n == 0 {
		return
	}
	if was == 0 || now.Sub(p.omitWarnedAt) >= failureRewarn {
		p.omitWarnedAt = now
		slog.Warn("gateway "+p.Name+" is longer than the gateway holds: the oldest automatic bans are not enforced",
			"omitted", n, "limit", limit)
	}
}

// Status returns a copy of the current state.
func (p *PushTracker) Status() PushStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.st
}

// PayloadHash identifies a payload (without its timestamp) to skip unchanged pushes.
func PayloadHash(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// PutJSON sends body to the gateway status port and turns a non-200 answer into an
// error that includes the gateway's message (e.g. "no ban store").
func PutJSON(req *http.Request, c *http.Client) error {
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 200 {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	detail := strings.TrimSpace(string(msg))
	if resp.StatusCode == http.StatusRequestEntityTooLarge {
		return fmt.Errorf("gateway answered 413: the list (%d bytes) exceeds the gateway's body limit", req.ContentLength)
	}
	if detail != "" && !strings.Contains(detail, "<") {
		return fmt.Errorf("gateway answered %d: %s", resp.StatusCode, detail)
	}
	return fmt.Errorf("gateway answered %d", resp.StatusCode)
}
