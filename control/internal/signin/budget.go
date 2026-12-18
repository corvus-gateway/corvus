package signin

import (
	"sync"
	"time"
)

// Budget limits the failed sign-ins of one login page (a host), whatever the clients:
// spreading the guesses of a shared PIN over many addresses does not get around it.
// Each attempt is counted before the credentials are checked (Allow) and given back
// when they were right (Refund), so concurrent attempts cannot overrun it. When Max
// attempts failed within Window, the page refuses sign-ins for Base; every further
// lock-out within Reset of the previous one doubles that time, up to Cap.
//
// Browsers that signed in to the page before (known devices) are not counted here,
// so people who use the site keep getting in while it is locked for everybody else.
type Budget struct {
	Max    int
	Window time.Duration
	Base   time.Duration // first lock-out
	Cap    time.Duration // longest lock-out
	Reset  time.Duration // quiet time after a lock-out that resets the doubling

	mu    sync.Mutex
	hosts map[int64]*hostBudget
}

type hostBudget struct {
	attempts []time.Time
	until    time.Time // locked until
	strikes  int       // lock-outs in a row
}

// NewBudget returns a budget of max failures per window per host.
func NewBudget(max int, window time.Duration) *Budget {
	return &Budget{Max: max, Window: window, Base: time.Minute, Cap: time.Hour, Reset: time.Hour}
}

func (b *Budget) get(id int64) *hostBudget {
	if b.hosts == nil {
		b.hosts = map[int64]*hostBudget{}
	}
	h := b.hosts[id]
	if h == nil {
		h = &hostBudget{}
		b.hosts[id] = h
	}
	return h
}

func (h *hostBudget) prune(now time.Time, window time.Duration) {
	i := 0
	for ; i < len(h.attempts) && now.Sub(h.attempts[i]) > window; i++ {
	}
	h.attempts = h.attempts[i:]
}

// Allow counts an attempt for host id unless the host is locked; when it is, it
// returns false and how long the lock still lasts. Safe on a nil *Budget (no limit).
func (b *Budget) Allow(id int64, now time.Time) (bool, time.Duration) {
	if b == nil || b.Max <= 0 {
		return true, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.get(id)
	if now.Before(h.until) {
		return false, h.until.Sub(now)
	}
	h.prune(now, b.Window)
	if len(h.attempts) >= b.Max {
		// the budget is spent: lock the page, longer for every lock-out in a row
		if h.until.IsZero() || now.Sub(h.until) > b.Reset {
			h.strikes = 0
		}
		d := b.Base << min(h.strikes, 20)
		if d > b.Cap || d <= 0 {
			d = b.Cap
		}
		h.strikes++
		h.until = now.Add(d)
		h.attempts = h.attempts[:0]
		return false, d
	}
	h.attempts = append(h.attempts, now)
	return true, 0
}

// Refund gives back an attempt counted by Allow (the credentials were right).
func (b *Budget) Refund(id int64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if h := b.hosts[id]; h != nil && len(h.attempts) > 0 {
		h.attempts = h.attempts[:len(h.attempts)-1]
	}
}
