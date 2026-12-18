package compiler

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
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
}
