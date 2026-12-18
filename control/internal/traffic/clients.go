package traffic

import (
	"hash/fnv"
	"net/netip"
	"time"
)

// Distinct clients per host, for the automatic "under attack" mode (Sample). A raw
// request count lets one client — or a handful — that sends many blocked or
// rate-limited requests decide the blocked share of a quiet host; counting clients
// gives each client a weight of at most one, however many requests it sends.
//
// Clients are counted only for the hosts named by TrackClients (the hosts in automatic
// mode), in 10-second slots covering the longest window, as 64-bit hashes of the client
// key: the IPv4 address, or the IPv6 /48. Automatic bans use the /64, but a single
// subscriber or tunnel often holds a whole /48 (65536 /64s), which would let one sender
// pose as as many clients as the threshold asks for. Each slot keeps at most
// clientSlotCap clients; once full, further new clients of that slot are not counted.
const (
	clientSlots   = 61 // validate.MaxUnderAttackWindow / fineStep, plus the slot being filled
	clientSlotCap = 2000
)

type clientSlot struct {
	start   int64
	all     map[uint64]struct{} // clients with a counted request
	blocked map[uint64]struct{} // of those, clients with a counted blocked request
}

type clientRing struct {
	slots [clientSlots]clientSlot
}

// clientHash returns the hash of the client key of a logged address (IPv4 address, or
// the /48 of an IPv6 address; IPv4-mapped IPv6 addresses count as the IPv4 address),
// false for anything else.
func clientHash(ip string) (uint64, bool) {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return 0, false
	}
	a = a.Unmap()
	h := fnv.New64a()
	if a.Is4() {
		b := a.As4()
		_, _ = h.Write(b[:])
	} else {
		b := a.As16()
		_, _ = h.Write([]byte{6})
		_, _ = h.Write(b[:6])
	}
	return h.Sum64(), true
}

// TrackClients sets the hosts whose distinct clients are counted (Sample); other hosts'
// counts are dropped.
func (c *Collector) TrackClients(hosts []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	want := map[string]bool{}
	for _, h := range hosts {
		want[h] = true
	}
	for h := range c.clients {
		if !want[h] {
			delete(c.clients, h)
		}
	}
	if c.clients == nil {
		c.clients = map[string]*clientRing{}
	}
	for h := range want {
		if c.clients[h] == nil {
			c.clients[h] = &clientRing{}
		}
	}
}

// countClient records the client of r for its host when the host is tracked (caller
// holds c.mu). Requests of banned clients and of clients the "under attack" challenge
// stops anyway (BN "c") are not counted.
func (c *Collector) countClient(ts int64, r *Record, blocked bool) {
	ring := c.clients[r.H]
	if ring == nil || r.BN != "" {
		return
	}
	k, ok := clientHash(r.IP)
	if !ok {
		return
	}
	start := ts - ts%fineStep
	s := &ring.slots[(start/fineStep)%clientSlots]
	if s.start != start || s.all == nil {
		if s.start > start && s.all != nil {
			return // older than the ring
		}
		*s = clientSlot{start: start, all: map[uint64]struct{}{}, blocked: map[uint64]struct{}{}}
	}
	if _, ok := s.all[k]; !ok {
		if len(s.all) >= clientSlotCap {
			return
		}
		s.all[k] = struct{}{}
	}
	if blocked {
		s.blocked[k] = struct{}{}
	}
}

// Sample is a host's traffic over a window, for the automatic "under attack" mode.
type Sample struct {
	// Requests of clients that are not banned (blocked or not), over Secs seconds.
	Requests int64
	// Counted are the requests that judge the blocked share: Requests without those of
	// clients the active mode's challenge stops anyway (they are refused or challenged
	// whatever they send, so they must not keep the mode on by themselves).
	Counted int64
	Blocked int64 // blocked or rate-limited among Counted
	Secs    int64
	// Distinct clients (IPv4 address or IPv6 /48) among Counted and how many of them had
	// at least one blocked or rate-limited request. Tracked is false while the host is not
	// tracked (TrackClients): the client counts are then unknown.
	Clients, BlockedClients int64
	Tracked                 bool
	// Normal is the host's average number of counted requests per window of the same
	// length over the rest of the last hour before the window (0 when the collector has
	// not seen any of it yet).
	Normal float64
}

// Sample returns host's traffic over the complete 10-second buckets of the last d
// (rounded up to 10 s, at most 10 minutes for the client counts, 1 h otherwise); the
// bucket still being filled is left out.
func (c *Collector) Sample(host string, d time.Duration, now time.Time) Sample {
	n := (int64(d.Seconds()) + fineStep - 1) / fineStep
	if n < 1 {
		n = 1
	}
	if n > fineSlots-1 {
		n = fineSlots - 1
	}
	out := Sample{Secs: n * fineStep}
	c.mu.Lock()
	defer c.mu.Unlock()
	ts := now.Unix()
	end := ts - ts%fineStep // start of the current, incomplete bucket
	from := end - n*fineStep
	s := c.hosts[host]
	if s != nil {
		for start := from; start < end; start += fineStep {
			if b := &s.fine[(start/fineStep)%fineSlots]; b.start == start {
				// banned clients are already refused at no cost: they must not keep a host
				// in "under attack" mode for everyone else
				out.Requests += b.count - b.banned
				out.Blocked += b.blocked - b.banned - b.unverifiedBlocked
				out.Counted += b.count - b.banned - b.unverified
			}
		}
		// the hour before the window (as far as the ring and the collector go back)
		first := end - (fineSlots-1)*fineStep
		if st := c.started.Unix(); st > first {
			first = st - st%fineStep + fineStep // the first complete bucket seen
		}
		var sum, buckets int64
		for start := first; start < from; start += fineStep {
			buckets++
			if b := &s.fine[(start/fineStep)%fineSlots]; b.start == start {
				sum += b.count - b.banned - b.unverified
			}
		}
		if buckets > 0 {
			out.Normal = float64(sum) * float64(n) / float64(buckets)
		}
	}
	ring := c.clients[host]
	if ring == nil {
		return out
	}
	out.Tracked = true
	all, blocked := map[uint64]struct{}{}, map[uint64]struct{}{}
	cfrom := from
	if m := end - (clientSlots-1)*fineStep; cfrom < m {
		cfrom = m
	}
	for start := cfrom; start < end; start += fineStep {
		sl := &ring.slots[(start/fineStep)%clientSlots]
		if sl.start != start || sl.all == nil {
			continue
		}
		for k := range sl.all {
			all[k] = struct{}{}
		}
		for k := range sl.blocked {
			blocked[k] = struct{}{}
		}
	}
	out.Clients, out.BlockedClients = int64(len(all)), int64(len(blocked))
	return out
}
