package autoban

import (
	"context"
	"fmt"
	"strings"

	"corvus/control/internal/store"
	"corvus/control/internal/traffic"
	"corvus/control/internal/validate"
)

// Hosts and paths left out of the suspected-scanner count (Settings.ScanExclude).
//
// An entry is a domain ("app.example.com") or a domain and a path prefix
// ("app.example.com/api/auth/"). 4xx responses of matching requests are not counted
// toward the scanner check (IncludeScans) or the "possible scanner" alert; everything
// else (security detections, bad behaviour, rate limits, attack blocking) still applies
// to them (bad behaviour has its own list, Settings.BadBehaviourExclude, in the same
// format but matched by the domain the request names). The domain may be any domain of a proxy host, or a subdomain covered by a
// host's wildcard domain ("api.example.org" on a host with "*.example.org"); requests
// are matched by the proxy host that served them.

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
	return normalizeExclude(in, "scanner exclusion")
}

// normalizeExclude normalises a list of "host" / "host/path-prefix" entries (scanner and
// bad-behaviour exclusions); what names an entry in errors.
func normalizeExclude(in []string, what string) ([]string, error) {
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
			return nil, fmt.Errorf("%s %q: %q is not a domain name", what, raw, d)
		}
		if p == "/" {
			p = ""
		}
		if len(p) > maxScanExcludePath {
			return nil, fmt.Errorf("%s %q: path is longer than %d characters", what, raw, maxScanExcludePath)
		}
		for _, r := range p {
			if r <= ' ' || r == 0x7f || r == '?' || r == '#' {
				return nil, fmt.Errorf("%s %q: path must be a path prefix without spaces, query or fragment", what, raw)
			}
			if r == '%' {
				// logged paths are decoded, so a percent-encoded prefix could never match
				return nil, fmt.Errorf("%s %q: write the path decoded, without %%-escapes", what, raw)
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
		return nil, fmt.Errorf("at most %d %ss", MaxScanExclude, what)
	}
	return out, nil
}

// scanMatcher returns the traffic.Collector scan-skip function for the (normalized)
// entries, or nil when there are none. names maps the domains of the proxy hosts to the
// name the gateway logs their requests under (hostNames); domains no host serves are
// matched as written.
func scanMatcher(entries []string, names hostNames) func(host, path string) bool {
	if len(entries) == 0 {
		return nil
	}
	whole := map[string]bool{}
	prefixes := map[string][]string{}
	for _, e := range entries {
		d, p := splitScanExclude(e)
		d = names.logged(d)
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
	applyScanExclude(ctx, s.Store, s.Traffic, set)
}

// InstallScanExclude hands the stored scanner exclusions to tc. Called at startup before
// traffic is counted, so they apply from the first request rather than from the first
// Service.Evaluate (which keeps them up to date afterwards).
func InstallScanExclude(ctx context.Context, st *store.Store, tc *traffic.Collector) {
	if st == nil {
		return
	}
	applyScanExclude(ctx, st, tc, Load(ctx, st))
}

func applyScanExclude(ctx context.Context, st *store.Store, tc *traffic.Collector, set Settings) {
	if tc == nil {
		return
	}
	var names hostNames
	if len(set.ScanExclude) > 0 && st != nil {
		hosts, err := st.ListProxyHosts(ctx)
		if err != nil {
			return // keep the previous exclusions
		}
		names = loggedNames(hosts)
	}
	tc.SetScanSkip(scanMatcher(set.ScanExclude, names))
}

// hostNames maps the domains of the proxy hosts to the host's first domain, the name
// the gateway logs requests under.
type hostNames struct {
	exact map[string]string // every domain of every host
	wild  map[string]string // suffix of each wildcard domain ("example.org" for "*.example.org")
}

// loggedNames builds the hostNames of hosts.
func loggedNames(hosts []store.ProxyHost) hostNames {
	n := hostNames{exact: map[string]string{}, wild: map[string]string{}}
	for _, h := range hosts {
		if len(h.Domains) == 0 {
			continue
		}
		first := strings.ToLower(h.Domains[0])
		for _, d := range h.Domains {
			d = strings.ToLower(d)
			if _, dup := n.exact[d]; !dup {
				n.exact[d] = first
			}
			if suf, ok := strings.CutPrefix(d, "*."); ok {
				if _, dup := n.wild[suf]; !dup {
					n.wild[suf] = first
				}
			}
		}
	}
	return n
}

// logged returns the name requests for domain d are logged under: the first domain of
// the host serving d, picked as nginx picks a server name (an exact name first, then the
// longest wildcard "*.suffix" that d is a subdomain of, at any depth), or d itself when
// no host serves it.
func (n hostNames) logged(d string) string {
	if h, ok := n.exact[d]; ok {
		return h
	}
	for rest := d; ; {
		i := strings.IndexByte(rest, '.')
		if i < 0 {
			return d
		}
		rest = rest[i+1:]
		if h, ok := n.wild[rest]; ok {
			return h
		}
	}
}
