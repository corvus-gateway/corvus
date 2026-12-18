package signin

import (
	"sync"
	"time"
)

// Event is a sign-in event administrators are notified of (alerts).
type Event struct {
	Kind   string // EventEnrolled or EventRecoveryUsed
	User   string
	Host   string // the host name the visitor used
	Client string
	Time   time.Time
}

const (
	EventEnrolled     = "enrolled"      // a user registered an authenticator
	EventRecoveryUsed = "recovery_used" // a user signed in with a recovery code
	maxEvents         = 100
)

// failure counts per host and minute, for the sign-in failure alert
const statMinutes = 60

type hostStats struct {
	name    string
	buckets [statMinutes]int
	minute  [statMinutes]int64 // the minute (Unix/60) each bucket counts
}

type stats struct {
	mu     sync.Mutex
	hosts  map[int64]*hostStats
	events []Event
}

func (st *stats) fail(hostID int64, name string, now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.hosts == nil {
		st.hosts = map[int64]*hostStats{}
	}
	h := st.hosts[hostID]
	if h == nil {
		h = &hostStats{}
		st.hosts[hostID] = h
	}
	h.name = name
	m := now.Unix() / 60
	i := int(m % statMinutes)
	if h.minute[i] != m {
		h.minute[i], h.buckets[i] = m, 0
	}
	h.buckets[i]++
}

func (st *stats) add(e Event) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.events) >= maxEvents {
		st.events = st.events[1:]
	}
	st.events = append(st.events, e)
}

// Failures returns the failed or refused sign-ins per host name within window (at most
// an hour) before now.
func (s *Service) Failures(window time.Duration, now time.Time) map[string]int {
	st := &s.stats
	st.mu.Lock()
	defer st.mu.Unlock()
	out := map[string]int{}
	mins := min(max(int64(window/time.Minute), 1), statMinutes)
	last := now.Unix() / 60
	first := last - mins + 1
	for _, h := range st.hosts {
		n := 0
		for i, m := range h.minute {
			if m >= first && m <= last {
				n += h.buckets[i]
			}
		}
		if n > 0 {
			out[h.name] += n
		}
	}
	return out
}

// DrainEvents returns the events since the last call.
func (s *Service) DrainEvents() []Event {
	st := &s.stats
	st.mu.Lock()
	defer st.mu.Unlock()
	out := st.events
	st.events = nil
	return out
}
