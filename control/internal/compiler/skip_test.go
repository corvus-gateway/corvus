package compiler

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

// Skip rules carry the checks they leave out into rules.json; the access log reads the
// attack-pattern detection through $corvus_x, which a skip rule can empty.
func TestRenderSkipRules(t *testing.T) {
	c, st := renderPagesEnv(t)
	ctx := context.Background()
	h := &store.ProxyHost{Domains: []string{"a.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 8080, Enabled: true}
	if err := st.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	rd := &store.RedirectionHost{Domains: []string{"old.example.com"}, ForwardScheme: "https", ForwardDomain: "a.example.com", HTTPCode: 301, Enabled: true}
	if err := st.SaveRedirectionHost(ctx, rd); err != nil {
		t.Fatal(err)
	}
	expr := store.Expression{Groups: [][]store.Condition{{{Field: "http.path", Operator: "starts_with", Value: []string{"/api/"}}}}}
	sk := &store.SecurityRule{Name: "api", Enabled: true, Action: "skip", Scope: "all", Expression: expr,
		Skip: []string{"challenge", "exploits:sqli", "body:react2shell"}}
	lg := &store.SecurityRule{Name: "log", Enabled: true, Action: "log", Scope: "all", Expression: expr, Skip: []string{"challenge"}}
	for _, r := range []*store.SecurityRule{sk, lg} {
		if err := st.SaveSecurityRule(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.SecurityRuleByID(ctx, sk.ID)
	if err != nil || !slices.Equal(got.Skip, sk.Skip) {
		t.Fatalf("stored skip rule: %+v %v", got, err)
	}
	dir := filepath.Join(t.TempDir(), "v1")
	if err := c.Render(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	raw := readFile(t, filepath.Join(dir, "rules.json"))
	var rules rulesFile
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		t.Fatal(err)
	}
	if len(rules.Rules) != 2 || rules.Rules[0].Action != "skip" || !slices.Equal(rules.Rules[0].Skip, sk.Skip) {
		t.Fatalf("skip rule: %+v", rules.Rules)
	}
	if rules.Rules[1].Skip != nil || strings.Count(raw, `"skip":`) != 1 {
		t.Errorf("other actions carry no skip list:\n%s", raw)
	}

	main := readFile(t, filepath.Join(dir, "nginx.conf"))
	// the log records $corvus_exploit_log, which falls back to $corvus_x (empty for a
	// skipped category) when the Lua exploit check set nothing
	for _, w := range []string{"map $corvus_xskip $corvus_x {", "\"\"      $corvus_x;", `\t$corvus_wr\t$corvus_exploit_log\t$limit_req_status\t`} {
		if strings.Count(main, w) == 0 {
			t.Errorf("nginx.conf: missing %q", w)
		}
	}
	if strings.Contains(main, `\t$corvus_exploit\t`) {
		t.Error("nginx.conf: the access log still reads $corvus_exploit")
	}
	// every server that logs sets the variable the map reads
	if n := strings.Count(main, `set $corvus_xskip "";`); n != strings.Count(main, `set $corvus_ban "";`) {
		t.Errorf("nginx.conf: %d servers set $corvus_xskip, %d set $corvus_ban", n, strings.Count(main, `set $corvus_ban "";`))
	}
	for _, f := range []string{"1.conf", "redirect-1.conf"} {
		if conf := readFile(t, filepath.Join(dir, "hosts", f)); !strings.Contains(conf, `set $corvus_xskip "";`) {
			t.Errorf("%s: $corvus_xskip not set", f)
		}
	}
	// every server that sets $corvus_xskip declares the variables of security exceptions
	for _, f := range []string{"nginx.conf", "hosts/1.conf", "hosts/redirect-1.conf"} {
		conf := readFile(t, filepath.Join(dir, f))
		n := strings.Count(conf, `set $corvus_xskip "";`)
		for _, v := range []string{`set $corvus_exc "";`, `set $corvus_rlx "";`} {
			if strings.Count(conf, v) != n || n == 0 {
				t.Errorf("%s: %d servers set $corvus_xskip, %d %s", f, n, strings.Count(conf, v), v)
			}
		}
	}
}

// Skip rules stored before 1.11.0 may name body results that are never skipped (a body
// the gateway could not inspect completely): those entries are dropped when rendering,
// and a rule left with nothing to skip is not rendered at all.
func TestRenderSkipRulesDropEvasion(t *testing.T) {
	c, st := renderPagesEnv(t)
	ctx := context.Background()
	h := &store.ProxyHost{Domains: []string{"a.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 8080, Enabled: true}
	if err := st.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	expr := store.Expression{Groups: [][]store.Condition{{{Field: "http.path", Operator: "starts_with", Value: []string{"/api/"}}}}}
	mixed := &store.SecurityRule{Name: "mixed", Enabled: true, Action: "skip", Scope: "all", Expression: expr,
		Skip: []string{"challenge", "body:regex-error", "body:multipart-anomaly"}}
	only := &store.SecurityRule{Name: "only", Enabled: true, Action: "skip", Scope: "all", Expression: expr,
		Skip: []string{"body:unparsed-json"}}
	for _, r := range []*store.SecurityRule{mixed, only} {
		if err := st.SaveSecurityRule(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(t.TempDir(), "v1")
	if err := c.Render(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	var rules rulesFile
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "rules.json"))), &rules); err != nil {
		t.Fatal(err)
	}
	if len(rules.Rules) != 1 || rules.Rules[0].ID != mixed.ID || !slices.Equal(rules.Rules[0].Skip, []string{"challenge"}) {
		t.Fatalf("rules: %+v", rules.Rules)
	}
	if hj := rules.Hosts[strconv.FormatInt(h.ID, 10)]; len(hj.Rules) != 1 {
		t.Fatalf("host rules: %+v", hj)
	}
}
