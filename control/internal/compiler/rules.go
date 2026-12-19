package compiler

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"corvus/control/internal/detections"
	"corvus/control/internal/ipset"
	"corvus/control/internal/netcfg"
	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// rules.json — read by gateway/lua/corvus/rules.lua at (re)load.
type rulesFile struct {
	Rules     []ruleJSON          `json:"rules"`
	Hosts     map[string]hostJSON `json:"hosts"`
	Geo       string              `json:"geo"`
	BlockPage string              `json:"block_page"`
	ErrorPage string              `json:"error_page"` // upstream errors 502/503/504
	// Page for the "challenge" rule action (built-in only).
	ChallengePage string `json:"challenge_page"`
	// Login page of hosts with a login page (built-in only, corvus/login.lua).
	LoginPage string `json:"login_page"`
	// Request-body signatures from the active rule bundle (empty: built-in list in Lua).
	BodySignatures []sigJSON `json:"body_signatures,omitempty"`
	// Every attack-pattern category and signature id with its category
	// (internal/detections).
	Detections map[string]string `json:"detections"`
	// The attack-pattern map as [category, PCRE] in map order: when the category the map
	// named is skipped or exempt, the gateway looks for the next one (corvus/rules.lua).
	ExploitPatterns [][2]string `json:"exploit_patterns"`
	// Security exceptions (ADR-010) that apply now: enabled, not expired, with at least
	// one proxy host. Hosts refer to them by index (hostJSON.Ex).
	Exceptions []exceptionJSON `json:"exceptions,omitempty"`
	// Verified bots (ADR-011), when an enabled proxy host uses them.
	Bots *botsJSON `json:"bots,omitempty"`
}

// exceptionJSON is one security exception for the gateway (corvus/exceptions.lua).
type exceptionJSON struct {
	ID    int64        `json:"id"`
	Match [][]condJSON `json:"m"`
	// Skip ids, cat:<category> expanded to the exploit and signature ids of the category.
	Skip []string `json:"skip"`
	// Expiry (unix seconds): the gateway stops applying it then, also while
	// corvus-control is stopped and has not rendered the configuration again.
	Exp int64 `json:"exp,omitempty"`
}

type sigJSON struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern"`
	Options string `json:"options"`
}

type ruleJSON struct {
	ID       int64        `json:"id"`
	Action   string       `json:"action"`
	Status   int          `json:"status"`
	SkipAuth bool         `json:"skip_auth"`
	Groups   [][]condJSON `json:"groups"`
	// Only for action "challenge" (gateway corvus/challenge.lua).
	Challenge *challengeJSON `json:"challenge,omitempty"`
	// Only for action "skip": the checks a matching request leaves out.
	Skip []string `json:"skip,omitempty"`
}

type challengeJSON struct {
	Mode       string `json:"mode"`       // js | cookie
	Difficulty int    `json:"difficulty"` // leading zero bits (js)
	TTL        int    `json:"ttl"`        // pass cookie lifetime, seconds
	Bind       string `json:"bind"`       // ip | ip_ua
}

type condJSON struct {
	Field           string   `json:"f"`
	Name            string   `json:"n,omitempty"`
	Op              string   `json:"op"`
	Values          []string `json:"v"`
	CaseInsensitive bool     `json:"ci,omitempty"`
	// ip.src: IP lists, as range files mapped by the gateway (corvus/iplist.lua). The
	// condition holds for an address in Values or in any of them.
	Lists []listFileJSON `json:"l,omitempty"`
}

// listFileJSON refers to a range file (internal/ipset) by path and SHA-256: the gateway
// refuses the configuration if the file is missing or does not match.
type listFileJSON struct {
	Path   string `json:"p"`
	SHA256 string `json:"h"`
}

type hostJSON struct {
	Rules    []int  `json:"rules"` // 1-based indexes into Rules, in evaluation order
	CF       bool   `json:"cf"`
	Exploits bool   `json:"exploits"`
	Body     string `json:"body"`     // off | log | block
	BodyMax  int    `json:"body_max"` // bytes
	// Bodies above BodyMax: "block" refuses them with body inspection in block mode,
	// except under OversizePass (path prefixes); "pass" lets them through.
	Oversize     string   `json:"oversize,omitempty"`
	OversizePass []string `json:"oversize_pass,omitempty"`
	// Attack-pattern categories not blocked, everywhere (no path) or under a prefix.
	ExploitExempt []exemptJSON `json:"exploit_exempt,omitempty"`
	// "Under attack" challenge settings (proxy hosts whose mode is not off). On: always
	// active; otherwise active while corvus-control has pushed an auto activation for
	// the host (corvus/underattack.lua).
	UnderAttack *underAttackJSON `json:"under_attack,omitempty"`
	// Login page (#294): only for hosts that have it on. Never carries the PIN hash: the
	// gateway asks corvus-control to check credentials (internal/signin).
	Login *loginJSON `json:"login,omitempty"`
	// Security exceptions that apply to the host: 1-based indexes into Exceptions, and the
	// stages they can change (detections.Stage* bits: 1 attack patterns, 2 body, 4
	// challenge, 8 rate limit, 16 access queue, 32 automatic bans).
	Ex  []int `json:"ex,omitempty"`
	Exf int   `json:"exf,omitempty"`
	// Verified bots: vb, fake, bot_ch (bots.go).
	hostBotJSON
}

type exemptJSON struct {
	Category string `json:"c"`
	Path     string `json:"p,omitempty"`
}

type loginJSON struct {
	Mode     string   `json:"mode"`      // pin | users
	Hours    int      `json:"hours"`     // session lifetime
	Exclude  []string `json:"exclude"`   // path prefixes that need no sign-in
	PassUser bool     `json:"pass_user"` // send X-Corvus-User (users mode)
}

type underAttackJSON struct {
	On bool `json:"on"`
	// Parent domain of the pass cookie (optional, corvus/challenge.lua).
	CookieDomain string `json:"cookie_domain,omitempty"`
	challengeJSON
}

// GeoFile is where the country database lives (written by internal/geoip).
func (p Paths) GeoFile() string {
	return filepath.ToSlash(filepath.Join(p.DataDir, "geoip", "country.bin"))
}

// redirectRuleKey is the rules.json key of a redirection host (proxy hosts use their id).
func redirectRuleKey(id int64) string { return "r" + strconv.FormatInt(id, 10) }

func (c *Compiler) rulePolicy(ctx context.Context, s *store.Store, hosts []store.ProxyHost, redirects []store.RedirectionHost) (*rulesFile, error) {
	rules, err := s.ListSecurityRules(ctx)
	if err != nil {
		return nil, err
	}
	lists, err := s.ListIPLists(ctx)
	if err != nil {
		return nil, err
	}
	listByID := map[int64][]string{}
	listKind := map[int64]string{}
	ipLists := &listFiles{c: c, lists: map[int64]store.IPList{}, refs: map[int64]listFileJSON{}}
	for _, l := range lists {
		lc := l
		if err := validate.IPList(&lc); err != nil {
			return nil, fmt.Errorf("list %d: %w", l.ID, err)
		}
		listByID[l.ID], listKind[l.ID] = lc.Items, lc.Kind
		ipLists.lists[l.ID] = lc
	}
	hostIDs := map[int64]bool{}
	for _, h := range hosts {
		hostIDs[h.ID] = true
	}
	out := &rulesFile{Rules: []ruleJSON{}, Hosts: map[string]hostJSON{}, Geo: c.P.GeoFile(),
		BlockPage:     filepath.ToSlash(filepath.Join(c.P.HTMLDir, "blocked.html")),
		ErrorPage:     filepath.ToSlash(filepath.Join(c.P.HTMLDir, "error.html")),
		ChallengePage: filepath.ToSlash(filepath.Join(c.P.HTMLDir, "challenge.html")),
		LoginPage:     filepath.ToSlash(filepath.Join(c.P.HTMLDir, "login.html"))}
	// signature id → category: the active bundle's signatures, else the built-in ones
	sigCats := map[string]string{}
	if c.Bundle != nil {
		if b := c.Bundle(); b != nil {
			for _, sg := range b.Signatures {
				out.BodySignatures = append(out.BodySignatures, sigJSON{ID: sg.ID, Pattern: sg.Pattern, Options: sg.Options})
				sigCats[sg.ID] = detections.SignatureCategory(sg.ID, sg.Category)
			}
		}
	}
	if len(out.BodySignatures) == 0 {
		for _, id := range detections.BuiltinSignatures() {
			sigCats[id] = detections.SignatureCategory(id, "")
		}
	}
	out.Detections = detections.DetectionMap(sigCats)
	for _, p := range detections.ExploitPatterns() {
		out.ExploitPatterns = append(out.ExploitPatterns, [2]string{p.Category, p.PCRE})
	}
	type scoped struct {
		all   bool
		hosts map[int64]bool
	}
	var scopes []scoped
	var dropped []int64 // skip rules that named body results that are never skipped
	defer func() {
		if len(dropped) > 0 {
			slog.Warn("security rules: skip rules name body results that are never skipped (bodies that could not be inspected completely); those entries are ignored", "rules", dropped)
		}
	}()
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		// Stored before 1.11.0, which refuses them: a skip rule never lets through a body
		// the gateway could not inspect completely. A rule left with nothing to skip
		// applies nowhere.
		if r.Action == "skip" {
			kept := []string{}
			for _, f := range r.Skip {
				if !detections.IsEvasion(strings.TrimSpace(f)) {
					kept = append(kept, f)
				}
			}
			if len(kept) != len(r.Skip) {
				dropped = append(dropped, r.ID)
				if len(kept) == 0 {
					continue
				}
				r.Skip = kept
			}
		}
		// A host-scoped rule whose hosts were all deleted applies nowhere: skip it
		// rather than failing every deployment.
		if r.Scope == "hosts" {
			var live []int64
			for _, h := range r.HostIDs {
				if hostIDs[h] {
					live = append(live, h)
				}
			}
			if len(live) == 0 {
				continue
			}
			r.HostIDs = live
		}
		rc := r
		// Defense in depth: never render a rule that would not pass validation.
		if err := validate.SecurityRule(&rc, func(id int64) string { return listKind[id] }, func(id int64) bool { return hostIDs[id] }); err != nil {
			return nil, fmt.Errorf("security rule %d: %w", r.ID, err)
		}
		rj := ruleJSON{ID: rc.ID, Action: rc.Action, Status: rc.StatusCode, SkipAuth: rc.SkipBasicAuth}
		if rc.Action == "challenge" {
			rj.Challenge = &challengeJSON{Mode: rc.ChallengeMode, Difficulty: rc.ChallengeDifficulty, TTL: rc.ChallengeTTL, Bind: rc.ChallengeBind}
		}
		if rc.Action == "skip" {
			rj.Skip = rc.Skip
		}
		for _, g := range rc.Expression.Groups {
			var cg []condJSON
			for _, cond := range g {
				cj := condJSON{Field: cond.Field, Name: cond.Name, Op: cond.Operator, Values: cond.Value, CaseInsensitive: cond.CI}
				if cond.Field == "ip.src" {
					nets, files, err := ipLists.encode(cond.Value)
					if err != nil {
						return nil, fmt.Errorf("security rule %d: %w", r.ID, err)
					}
					cj.Values, cj.Lists = nets, files
				}
				if cond.Field == "http.user_agent_list" {
					cj.Values = uaEntries(cond.Value, listByID)
				}
				cg = append(cg, cj)
			}
			rj.Groups = append(rj.Groups, cg)
		}
		out.Rules = append(out.Rules, rj)
		sc := scoped{all: rc.Scope == "all", hosts: map[int64]bool{}}
		for _, h := range rc.HostIDs {
			sc.hosts[h] = true
		}
		scopes = append(scopes, sc)
	}
	exc, err := c.exceptionPolicy(ctx, s, hosts, hostIDs, ipLists, sigCats)
	if err != nil {
		return nil, err
	}
	out.Exceptions = exc.list
	usesBots := false
	for _, h := range hosts {
		if !h.Enabled {
			continue
		}
		hj := hostJSON{Rules: []int{}, Ex: exc.hosts[h.ID], Exf: exc.stages[h.ID], CF: h.ClientIP == "cloudflare", Exploits: h.BlockExploits, Body: h.BodyInspection, BodyMax: h.BodyMaxKB * 1024}
		if h.BodyOversize == store.BodyOversizeBlock {
			hj.Oversize, hj.OversizePass = h.BodyOversize, h.BodyOversizePassPaths
		}
		for _, e := range h.ExploitExempt {
			hj.ExploitExempt = append(hj.ExploitExempt, exemptJSON{Category: e.Category, Path: e.Path})
		}
		if h.UnderAttack == "on" || h.UnderAttack == "auto" {
			uc := h.UnderAttackConfig
			validate.UnderAttackDefaults(&uc)
			hj.UnderAttack = &underAttackJSON{On: h.UnderAttack == "on", CookieDomain: uc.CookieDomain,
				challengeJSON: challengeJSON{Mode: uc.Mode, Difficulty: uc.Difficulty, TTL: uc.TTL, Bind: uc.Bind}}
		}
		if h.Login.Enabled {
			hj.Login = hostLoginJSON(h.Login)
		}
		hj.hostBotJSON = hostBots(h)
		usesBots = usesBots || hj.used()
		for i, sc := range scopes {
			if sc.all || sc.hosts[h.ID] {
				hj.Rules = append(hj.Rules, i+1)
			}
		}
		out.Hosts[strconv.FormatInt(h.ID, 10)] = hj
	}
	if usesBots {
		if out.Bots, err = c.botPolicy(ctx, s); err != nil {
			return nil, err
		}
	}
	// Redirection hosts get bans, rules that apply to all hosts and exploit blocking;
	// host-scoped rules target proxy hosts only.
	for _, h := range redirects {
		if !h.Enabled {
			continue
		}
		hj := hostJSON{Rules: []int{}, Exploits: h.BlockExploits, Body: "off", BodyMax: 1 << 20}
		for i, sc := range scopes {
			if sc.all {
				hj.Rules = append(hj.Rules, i+1)
			}
		}
		out.Hosts[redirectRuleKey(h.ID)] = hj
	}
	return out, nil
}

// hostLoginJSON is a host's login page for the gateway (defaults filled in).
func hostLoginJSON(l store.HostLogin) *loginJSON {
	hours := l.SessionHours
	if hours <= 0 {
		hours = validate.DefaultSessionHours
	}
	ex := append([]string{}, l.ExcludePaths...)
	return &loginJSON{Mode: l.Mode, Hours: hours, Exclude: ex, PassUser: l.Mode == store.LoginUsers && l.PassUser}
}

// uaEntries expands User-Agent list references into lower-cased, de-duplicated
// substrings (matched case-insensitively by the gateway, see corvus/ualist.lua).
func uaEntries(values []string, lists map[int64][]string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		id, ok := store.ListRef(v)
		if !ok {
			continue
		}
		for _, e := range lists[id] {
			e = strings.ToLower(e)
			if !seen[e] {
				seen[e] = true
				out = append(out, e)
			}
		}
	}
	return out
}

// listFiles turns the IP lists referenced by rules into range files (internal/ipset),
// once per list and rendering.
type listFiles struct {
	c     *Compiler
	lists map[int64]store.IPList // validated
	refs  map[int64]listFileJSON
}

// ListDir is the directory of the range files (<DataDir>/lists).
func (p Paths) ListDir() string { return filepath.Join(filepath.FromSlash(p.DataDir), "lists") }

func (c *Compiler) listDir() *ipset.Dir {
	if c.Lists != nil {
		return c.Lists
	}
	return &ipset.Dir{Path: c.P.ListDir()}
}

// encode splits the values of an ip.src condition into networks written in the rule
// (see encodeNets) and the range files of the lists it references.
func (lf *listFiles) encode(values []string) ([]string, []listFileJSON, error) {
	var inline []string
	var files []listFileJSON
	seen := map[int64]bool{}
	for _, v := range values {
		id, ok := store.ListRef(v)
		if !ok {
			inline = append(inline, v)
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ref, err := lf.file(id)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, ref)
	}
	nets, err := encodeNets(inline)
	return nets, files, err
}

// file returns the range file of IP list id: the stored file of an IP feed, or one
// written from the entries of a list kept in the database. A feed whose file is missing
// or damaged (for example after restoring a backup, which does not carry them) is used
// as an empty list, as before its first download; the feeds service downloads it again
// at once and redeploys.
func (lf *listFiles) file(id int64) (listFileJSON, error) {
	if ref, ok := lf.refs[id]; ok {
		return ref, nil
	}
	l, ok := lf.lists[id]
	if !ok {
		return listFileJSON{}, fmt.Errorf("IP list %d does not exist", id)
	}
	dir := lf.c.listDir()
	var set *ipset.Set
	hash := ""
	if l.DataHash != "" {
		if _, err := dir.Check(l.DataHash); err == nil {
			hash = l.DataHash
			dir.Touch(hash) // in use: a concurrent cleanup must spare it
		} else {
			slog.Warn("IP list entries unavailable, the list is empty until it is downloaded again", "list", l.Name, "err", err)
			set = &ipset.Set{}
		}
	} else {
		var err error
		if set, err = ipset.FromEntries(l.Items); err != nil {
			return listFileJSON{}, fmt.Errorf("IP list %d: %w", id, err)
		}
	}
	if hash == "" {
		info, err := dir.Write(set)
		if err != nil {
			return listFileJSON{}, fmt.Errorf("IP list %d: %w", id, err)
		}
		hash = info.Hash
	}
	ref := listFileJSON{Path: filepath.ToSlash(dir.File(hash)), SHA256: hash}
	lf.refs[id] = ref
	return ref, nil
}

// encodeNets encodes networks entered in a condition as "<hex network bytes>/<prefix>"
// (IPv4: 8 hex digits, IPv6: 32) for the Lua matcher.
func encodeNets(raw []string) ([]string, error) {
	nets, err := netcfg.ParseCIDRs(raw)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(nets))
	for _, n := range nets {
		ones, _ := n.Mask.Size()
		ip := n.IP
		if v4 := ip.To4(); v4 != nil {
			ip = v4
		}
		out = append(out, hex.EncodeToString(ip)+"/"+strconv.Itoa(ones))
	}
	return out, nil
}

// exceptionSet is the rendered exceptions and, per proxy host, the indexes of those that
// apply and their stages.
type exceptionSet struct {
	list   []exceptionJSON
	hosts  map[int64][]int
	stages map[int64]int
}

// exceptionPolicy renders the security exceptions that apply now: enabled, not expired,
// and with at least one enabled proxy host (scope all: every proxy host; an exception
// whose hosts were all deleted applies nowhere). Each is validated again first.
func (c *Compiler) exceptionPolicy(ctx context.Context, s *store.Store, hosts []store.ProxyHost, hostIDs map[int64]bool,
	ipLists *listFiles, sigCats map[string]string) (exceptionSet, error) {
	set := exceptionSet{hosts: map[int64][]int{}, stages: map[int64]int{}}
	list, err := s.ListSecurityExceptions(ctx)
	if err != nil {
		return set, err
	}
	enabled := map[int64]bool{}
	for _, h := range hosts {
		enabled[h.ID] = h.Enabled
	}
	listKind := func(id int64) string {
		if l, ok := ipLists.lists[id]; ok {
			return l.Kind
		}
		return ""
	}
	now := time.Now()
	for _, e := range list {
		if !e.Enabled || e.Expired(now) {
			continue
		}
		var targets []int64
		if e.Scope == "all" {
			for _, h := range hosts {
				if h.Enabled {
					targets = append(targets, h.ID)
				}
			}
		} else {
			live := []int64{}
			for _, h := range e.HostIDs {
				if hostIDs[h] {
					live = append(live, h)
					if enabled[h] {
						targets = append(targets, h)
					}
				}
			}
			if len(live) == 0 {
				continue // orphaned
			}
			e.HostIDs = live
		}
		if len(targets) == 0 {
			continue
		}
		ec := e
		// Defense in depth: never render an exception that would not pass validation.
		if err := validate.SecurityException(&ec, validate.ConfirmClasses, time.Time{}, listKind, func(id int64) bool { return hostIDs[id] }); err != nil {
			return set, fmt.Errorf("security exception %d: %w", e.ID, err)
		}
		ej := exceptionJSON{ID: ec.ID, Skip: detections.Expand(ec.Skips, sigCats)}
		if ec.ExpiresAt != nil {
			ej.Exp = ec.ExpiresAt.Unix()
		}
		for _, g := range ec.Match.Groups {
			var cg []condJSON
			for _, cond := range g {
				cj := condJSON{Field: cond.Field, Name: cond.Name, Op: cond.Operator, Values: cond.Value, CaseInsensitive: cond.CI}
				if cond.Field == "ip.src" {
					nets, files, err := ipLists.encode(cond.Value)
					if err != nil {
						return set, fmt.Errorf("security exception %d: %w", e.ID, err)
					}
					cj.Values, cj.Lists = nets, files
				}
				cg = append(cg, cj)
			}
			ej.Match = append(ej.Match, cg)
		}
		set.list = append(set.list, ej)
		idx, stage := len(set.list), detections.StageOf(ej.Skip)
		for _, h := range targets {
			set.hosts[h] = append(set.hosts[h], idx)
			set.stages[h] |= stage
		}
	}
	return set, nil
}
