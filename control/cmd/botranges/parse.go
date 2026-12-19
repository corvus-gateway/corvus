package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"corvus/control/internal/bots"
)

// googleList is the format Google, Bing, Apple and DuckDuckGo publish. Decoded strictly:
// a key we do not know is an error, so a change of the schema fails the CI check instead
// of being read wrongly.
type googleList struct {
	CreationTime string `json:"creationTime"`
	Prefixes     []struct {
		IPv4 string `json:"ipv4Prefix,omitempty"`
		IPv6 string `json:"ipv6Prefix,omitempty"`
	} `json:"prefixes"`
}

// parseGoogle returns the networks of a list in the "google" format and its creationTime.
func parseGoogle(b []byte) ([]netip.Prefix, string, error) {
	if len(b) > bots.MaxSourceBytes {
		return nil, "", fmt.Errorf("list of %d bytes, more than %d", len(b), bots.MaxSourceBytes)
	}
	var l googleList
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&l); err != nil {
		return nil, "", fmt.Errorf("unexpected format: %w", err)
	}
	if d.More() {
		return nil, "", errors.New("unexpected format: trailing data")
	}
	if l.Prefixes == nil {
		return nil, "", errors.New("unexpected format: no prefixes")
	}
	var out []netip.Prefix
	for i, e := range l.Prefixes {
		if (e.IPv4 == "") == (e.IPv6 == "") {
			return nil, "", fmt.Errorf("prefix %d: exactly one of ipv4Prefix and ipv6Prefix is expected", i)
		}
		v, want4 := e.IPv4, true
		if v == "" {
			v, want4 = e.IPv6, false
		}
		p, err := parseNet(v)
		if err != nil {
			return nil, "", err
		}
		if p.Addr().Is4() != want4 {
			return nil, "", fmt.Errorf("%s listed under the wrong family", v)
		}
		out = append(out, p)
		if len(out) > bots.MaxPrefixesPerBot {
			return nil, "", fmt.Errorf("more than %d networks", bots.MaxPrefixesPerBot)
		}
	}
	return out, l.CreationTime, nil
}

// parsePlain returns the networks of a list with one address or network per line; blank
// lines and # comments are skipped.
func parsePlain(b []byte) ([]netip.Prefix, error) {
	if len(b) > bots.MaxSourceBytes {
		return nil, fmt.Errorf("list of %d bytes, more than %d", len(b), bots.MaxSourceBytes)
	}
	var out []netip.Prefix
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 4096), 4096)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		p, err := parseNet(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		out = append(out, p)
		if len(out) > bots.MaxPrefixesPerBot {
			return nil, fmt.Errorf("more than %d networks", bots.MaxPrefixesPerBot)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("no networks")
	}
	return out, nil
}

// parseNet parses an address (a /32 or /128) or a network in canonical form, and refuses
// what bots.CheckPrefix refuses.
func parseNet(s string) (netip.Prefix, error) {
	var p netip.Prefix
	if strings.Contains(s, "/") {
		var err error
		if p, err = netip.ParsePrefix(s); err != nil {
			return p, fmt.Errorf("invalid network %q", s)
		}
	} else {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return p, fmt.Errorf("invalid address %q", s)
		}
		p = netip.PrefixFrom(a, a.BitLen())
	}
	p = p.Masked()
	if err := bots.CheckPrefix(p); err != nil {
		return p, err
	}
	return p, nil
}

// fetcher downloads one list.
type fetcher func(ctx context.Context, url string) ([]byte, error)

// httpFetcher downloads over HTTPS only (redirects included), at most
// bots.MaxSourceBytes, with a timeout.
func httpFetcher(client *http.Client) fetcher {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("redirect to %s refused: not HTTPS", req.URL.Redacted())
		}
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	}
	return func(ctx context.Context, url string) ([]byte, error) {
		if !strings.HasPrefix(url, "https://") {
			return nil, fmt.Errorf("%s: not HTTPS", url)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "corvus-botranges (+https://corvusgateway.org)")
		res, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: HTTP %d", url, res.StatusCode)
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, bots.MaxSourceBytes+1))
		if err != nil {
			return nil, err
		}
		if len(b) > bots.MaxSourceBytes {
			return nil, fmt.Errorf("%s: more than %d bytes", url, bots.MaxSourceBytes)
		}
		return b, nil
	}
}

// buildBot downloads and parses the sources of one bot: its networks deduplicated and
// sorted, IPv4 first.
func buildBot(ctx context.Context, get fetcher, b bots.Bot) (bots.SnapBot, error) {
	sb := bots.SnapBot{V4: []string{}, V6: []string{}}
	seen := map[netip.Prefix]bool{}
	var all []netip.Prefix
	for _, src := range b.Sources {
		raw, err := get(ctx, src.URL)
		if err != nil {
			return sb, err
		}
		var nets []netip.Prefix
		vt := ""
		switch src.Format {
		case bots.FormatGoogle:
			nets, vt, err = parseGoogle(raw)
		case bots.FormatPlain:
			nets, err = parsePlain(raw)
		default:
			err = fmt.Errorf("unknown format %q", src.Format)
		}
		if err != nil {
			return sb, fmt.Errorf("%s: %w", src.URL, err)
		}
		sum := sha256.Sum256(raw)
		sb.Sources = append(sb.Sources, bots.SnapSource{URL: src.URL, SHA256: hex.EncodeToString(sum[:]), VendorTime: vt})
		for _, p := range nets {
			if !seen[p] {
				seen[p] = true
				all = append(all, p)
			}
		}
	}
	if len(all) == 0 {
		return sb, errors.New("no networks")
	}
	if len(all) > bots.MaxPrefixesPerBot {
		return sb, fmt.Errorf("%d networks, more than %d", len(all), bots.MaxPrefixesPerBot)
	}
	slices.SortFunc(all, func(a, b netip.Prefix) int {
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c
		}
		return a.Bits() - b.Bits()
	})
	for _, p := range all {
		if p.Addr().Is4() {
			sb.V4 = append(sb.V4, p.String())
		} else {
			sb.V6 = append(sb.V6, p.String())
		}
	}
	return sb, nil
}

// build makes a new snapshot of every catalogue bot. With an old snapshot, a bot that
// lost more than half of its networks is refused unless force is set: a vendor's broken
// list must not silently turn its crawlers into "fake".
func build(ctx context.Context, get fetcher, c *bots.Catalog, old *bots.Snapshot, force bool, now time.Time) (*bots.Snapshot, error) {
	s := &bots.Snapshot{Version: 1, Generated: now.UTC().Truncate(time.Second), Bots: map[string]bots.SnapBot{}}
	for _, b := range c.Bots {
		sb, err := buildBot(ctx, get, b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", b.ID, err)
		}
		if old != nil && !force {
			if ob, ok := old.Bots[b.ID]; ok {
				before, after := len(ob.V4)+len(ob.V6), len(sb.V4)+len(sb.V6)
				if after*2 < before {
					return nil, fmt.Errorf("%s: %d networks, down from %d (more than half removed); run with -force if this is right", b.ID, after, before)
				}
			}
		}
		s.Bots[b.ID] = sb
	}
	if err := s.Validate(c); err != nil {
		return nil, err
	}
	return s, nil
}

// encode is ranges.json: indented, one network per line, so changes review as diffs.
func encode(s *bots.Snapshot) ([]byte, error) {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	b = append(b, '\n')
	if len(b) > bots.MaxSnapshotBytes {
		return nil, fmt.Errorf("snapshot of %d bytes, more than %d", len(b), bots.MaxSnapshotBytes)
	}
	return b, nil
}

// diff describes how the networks of new differ from old, one line per changed bot; nil
// when they are the same.
func diff(old, new *bots.Snapshot) []string {
	var out []string
	ids := []string{}
	for id := range new.Bots {
		ids = append(ids, id)
	}
	for id := range old.Bots {
		if _, ok := new.Bots[id]; !ok {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		o, n := old.Bots[id], new.Bots[id]
		before := map[string]bool{}
		for _, v := range slices.Concat(o.V4, o.V6) {
			before[v] = true
		}
		added, removed := 0, 0
		for _, v := range slices.Concat(n.V4, n.V6) {
			if before[v] {
				delete(before, v)
			} else {
				added++
			}
		}
		removed = len(before)
		if added > 0 || removed > 0 {
			out = append(out, fmt.Sprintf("%s: %d networks added, %d removed (%d now)", id, added, removed, len(n.V4)+len(n.V6)))
		}
	}
	return out
}
