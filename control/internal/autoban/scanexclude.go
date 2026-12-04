package autoban

import (
	"context"
	"fmt"
	"strings"

	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// Hosts and paths left out of the suspected-scanner count (Settings.ScanExclude).
//
// An entry is a domain ("app.example.com") or a domain and a path prefix
// ("app.example.com/api/auth/"). 4xx responses of matching requests are not counted
// toward the scanner check (IncludeScans) or the "possible scanner" alert; everything
// else (security detections, bad behaviour, rate limits, attack blocking) still applies
// to them. The domain may be any domain of a proxy host; requests are matched by the
// proxy host that served them.

// MaxScanExclude is the largest number of entries in Settings.ScanExclude.
const MaxScanExclude = 100

const maxScanExcludePath = 200

// splitScanExclude splits an entry into its domain and path prefix ("" = whole host).
func splitScanExclude(e string) (domain, prefix string) {
	if i := strings.IndexByte(e, '/'); i >= 0 {
		return e[:i], e[i:]
	}
	return e, ""
}

// normalizeScanExclude trims, lower-cases the domain, drops empty and duplicate entries
// and checks them. A prefix of "/" is the whole host.
func normalizeScanExclude(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range in {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		e = strings.TrimPrefix(strings.TrimPrefix(e, "https://"), "http://")
		d, p := splitScanExclude(e)
		d = strings.ToLower(d)
		if !validate.Domain(d) {
			return nil, fmt.Errorf("scanner exclusion %q: %q is not a domain name", raw, d)
		}
		if p == "/" {
			p = ""
		}
		if len(p) > maxScanExcludePath {
			return nil, fmt.Errorf("scanner exclusion %q: path is longer than %d characters", raw, maxScanExcludePath)
		}
		for _, r := range p {
			if r <= ' ' || r == 0x7f || r == '?' || r == '#' {
				return nil, fmt.Errorf("scanner exclusion %q: path must be a path prefix without spaces, query or fragment", raw)
			}
		}
		e = d + p
		if seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	if len(out) > MaxScanExclude {
		return nil, fmt.Errorf("at most %d scanner exclusions", MaxScanExclude)
	}
	return out, nil
}

// scanMatcher returns the traffic.Collector scan-skip function for the (normalized)
// entries, or nil when there are none. primary maps every domain of a proxy host to its
// first domain, the name the gateway logs requests under; domains not in it are matched
// as written.
func scanMatcher(entries []string, primary map[string]string) func(host, path string) bool {
	if len(entries) == 0 {
		return nil
	}
	whole := map[string]bool{}
	prefixes := map[string][]string{}
	for _, e := range entries {
		d, p := splitScanExclude(e)
		if h, ok := primary[d]; ok {
			d = h
		}
		if p == "" {
			whole[d] = true
		} else {
			prefixes[d] = append(prefixes[d], p)
		}
	}
	return func(host, path string) bool {
		host = strings.ToLower(host)
		if whole[host] {
			return true
		}
		for _, p := range prefixes[host] {
			if strings.HasPrefix(path, p) {
				return true
			}
		}
		return false
	}
}

// applyScanExclude hands the scanner exclusions of set to the traffic collector.
func (s *Service) applyScanExclude(ctx context.Context, set Settings) {
	if s.Traffic == nil {
		return
	}
	var primary map[string]string
	if len(set.ScanExclude) > 0 && s.Store != nil {
		hosts, err := s.Store.ListProxyHosts(ctx)
		if err != nil {
			return // keep the previous exclusions
		}
		primary = primaryDomains(hosts)
	}
	s.Traffic.SetScanSkip(scanMatcher(set.ScanExclude, primary))
}

// primaryDomains maps each domain of each proxy host to the host's first domain.
func primaryDomains(hosts []store.ProxyHost) map[string]string {
	m := map[string]string{}
	for _, h := range hosts {
		if len(h.Domains) == 0 {
			continue
		}
		for _, d := range h.Domains {
			d = strings.ToLower(d)
			if _, dup := m[d]; !dup {
				m[d] = strings.ToLower(h.Domains[0])
			}
		}
	}
	return m
}
