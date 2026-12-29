package traffic

import (
	"log/slog"
	"net/netip"
	"sort"
	"time"
)

// Client keys: detections and per-client request counts are kept per IPv4 address and
// per IPv6 /64, the unit automatic bans cover (an IPv6 host can use any address of its
// /64). Counting per address would let one client spread its detections over many
// addresses of its /64 and fill the tracking limits with entries of one request each.

// isPlainIPv4 reports whether ip is a canonical dotted-quad IPv4 address (no leading
// zeros, each octet 0..255), matching netip.ParseAddr's acceptance of IPv4 literals.
func isPlainIPv4(ip string) bool {
	if len(ip) < 7 || len(ip) > 15 {
		return false
	}
	dots := 0
	val := 0
	digits := 0
	for i := 0; i < len(ip); i++ {
		c := ip[i]
		if c == '.' {
			if digits == 0 || dots >= 3 {
				return false
			}
			dots++
			val = 0
			digits = 0
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
		if digits == 1 && val == 0 {
			return false // leading zero
		}
		val = val*10 + int(c-'0')
		if val > 255 {
			return false
		}
		digits++
	}
	return dots == 3 && digits > 0
}

// ClientKey returns the client key of an address: the IPv4 address ("192.0.2.7", also
// for an IPv4-mapped IPv6 address such as ::ffff:192.0.2.7), or the IPv6 /64 written as
// a CIDR ("2001:db8:1:2::/64"). "" for anything else (an invalid address, a zone ID).
func ClientKey(ip string) string {
	if isPlainIPv4(ip) {
		return ip
	}
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Zone() != "" {
		return ""
	}
	a = a.Unmap()
	if a.Is4() {
		return a.String()
	}
	return netip.PrefixFrom(a, 64).Masked().String()
}

// clientAddr returns the address as recorded: an IPv4-mapped IPv6 address in IPv4 form
// (a trusted proxy on a dual-stack socket reports IPv4 clients that way), others as is.
func clientAddr(ip string) string {
	if ip == "" || ip[0] != ':' && ip[0] != '0' {
		return ip // every spelling of a mapped address starts with one of these
	}
	if a, err := netip.ParseAddr(ip); err == nil && a.Is4In6() {
		return a.Unmap().String()
	}
	return ip
}

// restoredKey turns a client entry of an older snapshot (one address) into its client
// key; entries already keyed (or unreadable) stay as they are.
func restoredKey(s string) string {
	if k := ClientKey(s); k != "" {
		return k
	}
	return s
}

// pruneNeed is the part of a full table freed at once when a new client must be added:
// rebuilding the totals costs one pass over the table, so it runs once per this many
// new clients and not for every one.
const pruneNeed = 10 // 1/10 of the limit

// evictWarnEvery limits the warning about evicted client entries.
const evictWarnEvery = time.Hour

// lowest returns the smallest weight t such that the entries with weight <= t add up to
// at least need (weights: one per key, with the entries it holds in sizes).
func lowest(weights map[string]int64, sizes func(string) (total, inSlot int), needTotal, needSlot int) int64 {
	type kw struct {
		k string
		w int64
	}
	list := make([]kw, 0, len(weights))
	for k, w := range weights {
		list = append(list, kw{k, w})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].w < list[j].w })
	var t int64
	freedTotal, freedSlot := 0, 0
	for _, x := range list {
		if freedTotal >= needTotal && freedSlot >= needSlot {
			break
		}
		t = x.w
		a, b := sizes(x.k)
		freedTotal += a
		freedSlot += b
	}
	return t
}

// pruneSources makes room in the per-client detection counts for a new client in slot b
// (caller holds c.mu): the clients with the fewest detections over the whole hour are
// dropped from every slot until a tenth of each full limit is free. A client with many
// detections is never dropped for one that has few, so a flood of new addresses cannot
// push an active attacker out of the counts that automatic bans and alerts read.
func (c *Collector) pruneSources(b *srcSlot, now time.Time) {
	weights := map[string]int64{}
	slots := map[string]int{}
	for i := range c.src {
		for k, a := range c.src[i].ips {
			for _, n := range a.kinds {
				weights[k] += n
			}
			slots[k]++
		}
	}
	needTotal, needSlot := 0, 0
	if c.srcN >= srcTotalCap {
		needTotal = srcTotalCap / pruneNeed
	}
	if len(b.ips) >= srcIPCap {
		needSlot = srcIPCap / pruneNeed
	}
	t := lowest(weights, func(k string) (int, int) {
		in := 0
		if _, ok := b.ips[k]; ok {
			in = 1
		}
		return slots[k], in
	}, needTotal, needSlot)
	evicted := 0
	for i := range c.src {
		s := &c.src[i]
		for k := range s.ips {
			if weights[k] <= t {
				delete(s.ips, k)
				c.srcN--
				evicted++
			}
		}
	}
	c.srcEvicted += int64(evicted)
	c.warnEvicted(now, "detection counts per client reached their limit; clients with the fewest detections were dropped", evicted)
}

// pruneIPStats does the same for the per-client request counts of one minute (scanner
// detection): the clients with the fewest requests make room.
func (c *Collector) pruneIPStats(m *minute, now time.Time) {
	weights := make(map[string]int64, len(m.ipst))
	for k, st := range m.ipst {
		weights[k] = st.n
	}
	t := lowest(weights, func(string) (int, int) { return 1, 0 }, ipCap/pruneNeed, 0)
	evicted := 0
	for k, st := range m.ipst {
		if st.n <= t {
			delete(m.ipst, k)
			evicted++
		}
	}
	c.srcEvicted += int64(evicted)
	c.warnEvicted(now, "request counts per client reached their limit; clients with the fewest requests were dropped", evicted)
}

func (c *Collector) warnEvicted(now time.Time, msg string, n int) {
	if n == 0 || now.Sub(c.evictWarned) < evictWarnEvery {
		return
	}
	c.evictWarned = now
	slog.Warn(msg+" (many different client addresses: possibly an attack spread over many addresses)", "dropped", n)
}

// EvictedClients returns how many per-client entries were dropped to make room since
// the start (the counts automatic bans and security alerts read were full).
func (c *Collector) EvictedClients() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.srcEvicted
}
