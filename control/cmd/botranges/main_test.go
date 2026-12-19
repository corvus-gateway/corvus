package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/bots"
)

func googleJSON(prefixes ...string) string {
	var b strings.Builder
	b.WriteString(`{"creationTime":"2024-01-03T10:00:00.121331","prefixes":[`)
	for i, p := range prefixes {
		if i > 0 {
			b.WriteString(",")
		}
		key := "ipv4Prefix"
		if strings.Contains(p, ":") {
			key = "ipv6Prefix"
		}
		fmt.Fprintf(&b, `{%q:%q}`, key, p)
	}
	b.WriteString("]}")
	return b.String()
}

func TestParseGoogle(t *testing.T) {
	nets, vt, err := parseGoogle([]byte(googleJSON("66.249.66.0/27", "2001:4860:4801:10::/64")))
	if err != nil || len(nets) != 2 || vt != "2024-01-03T10:00:00.121331" {
		t.Fatalf("%v %v %q", nets, err, vt)
	}
}

func TestParseGoogleRejects(t *testing.T) {
	many := make([]string, bots.MaxPrefixesPerBot+1)
	for i := range many {
		many[i] = fmt.Sprintf("66.%d.%d.0/24", 100+i/256, i%256)
	}
	cases := map[string]string{
		"unknown key":     `{"creationTime":"x","syncToken":"1","prefixes":[]}`,
		"unknown in item": `{"prefixes":[{"ipv4Prefix":"66.249.66.0/27","service":"x"}]}`,
		"both families":   `{"prefixes":[{"ipv4Prefix":"66.249.66.0/27","ipv6Prefix":"2001:4860::/64"}]}`,
		"no family":       `{"prefixes":[{}]}`,
		"wrong family":    `{"prefixes":[{"ipv4Prefix":"2001:4860::/64"}]}`,
		"no prefixes":     `{"creationTime":"x"}`,
		"wide":            googleJSON("66.0.0.0/8"),
		"wide v6":         googleJSON("2001::/16"),
		"bogon":           googleJSON("10.0.0.0/24"),
		"bogon v6":        googleJSON("fd00::/64"),
		"invalid":         googleJSON("66.249.66.0/33"),
		"too many":        googleJSON(many...),
		"too large":       `{"prefixes":[]}` + strings.Repeat(" ", bots.MaxSourceBytes),
		"trailing":        googleJSON("66.249.66.0/27") + "{}",
		"not json":        `<html>`,
	}
	for name, raw := range cases {
		if _, _, err := parseGoogle([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParsePlain(t *testing.T) {
	nets, err := parsePlain([]byte("# UptimeRobot\n\n3.12.251.153\r\n2604:a880:800:14:0:1:68bb:e000  # probe\n66.249.66.0/27\n"))
	if err != nil || len(nets) != 3 || nets[0].Bits() != 32 || nets[1].Bits() != 128 || nets[2].String() != "66.249.66.0/27" {
		t.Fatalf("%v %v", nets, err)
	}
	for name, raw := range map[string]string{
		"empty":     "# nothing\n\n",
		"invalid":   "3.12.251.153\nnot-an-ip\n",
		"bogon":     "127.0.0.1\n",
		"too large": strings.Repeat("#", bots.MaxSourceBytes+1),
		"too many":  strings.Repeat("3.12.251.153\n", bots.MaxPrefixesPerBot+1),
		"long line": strings.Repeat("1", 5000) + "\n",
		"bad cidr":  "3.12.251.0/40\n",
	} {
		if _, err := parsePlain([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// fakeVendors serves the lists of a small catalogue.
func fakeVendors(t *testing.T, google, plain string) (*bots.Catalog, fetcher) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g.json":
			fmt.Fprint(w, google)
		case "/p.txt":
			fmt.Fprint(w, plain)
		case "/redirect-http":
			http.Redirect(w, r, "http://"+r.Host+"/g.json", http.StatusMovedPermanently)
		case "/big":
			w.Write(bytes.Repeat([]byte(" "), bots.MaxSourceBytes+1))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	raw := fmt.Sprintf(`{"version":1,"bots":[
		{"id":"gbot","name":"G","category":"search","tokens":["gbot-token"],"sources":[{"url":"%[1]s/g.json","format":"google"}],"rdns":["gbot.example.com"]},
		{"id":"mon","name":"M","category":"monitoring","tokens":["monitor/"],"sources":[{"url":"%[1]s/p.txt","format":"plain"}]}]}`, srv.URL)
	c, err := bots.ParseCatalog([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return c, httpFetcher(srv.Client())
}

func TestFetchHTTPSOnly(t *testing.T) {
	ctx := context.Background()
	if _, err := httpFetcher(nil)(ctx, "http://example.com/x"); err == nil {
		t.Error("plain HTTP accepted")
	}
	c2, get2 := fakeVendors(t, googleJSON("66.249.66.0/27"), "3.12.251.153\n")
	base := strings.TrimSuffix(c2.Bots[0].Sources[0].URL, "/g.json")
	if _, err := get2(ctx, base+"/redirect-http"); err == nil || !strings.Contains(err.Error(), "not HTTPS") {
		t.Errorf("redirect to HTTP: %v", err)
	}
	if _, err := get2(ctx, base+"/big"); err == nil {
		t.Error("oversized list accepted")
	}
	if _, err := get2(ctx, base+"/missing"); err == nil {
		t.Error("404 accepted")
	}
	if b, err := get2(ctx, base+"/g.json"); err != nil || !strings.Contains(string(b), "66.249.66.0/27") {
		t.Errorf("%s %v", b, err)
	}
}

func TestBuildAndShrink(t *testing.T) {
	c, get := fakeVendors(t, googleJSON("66.249.66.0/27", "66.249.66.32/27", "66.249.66.0/27", "2001:4860:4801:10::/64"), "3.12.251.153\n# x\n")
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	s, err := build(context.Background(), get, c, nil, false, now)
	if err != nil {
		t.Fatal(err)
	}
	g := s.Bots["gbot"]
	if len(g.V4) != 2 || len(g.V6) != 1 || len(g.Sources) != 1 || g.Sources[0].VendorTime == "" || len(g.Sources[0].SHA256) != 64 {
		t.Fatalf("%+v", g)
	}
	if !s.Generated.Equal(now) {
		t.Fatal(s.Generated)
	}
	// a bot that lost more than half of its networks needs force
	c2, get2 := fakeVendors(t, googleJSON("66.249.66.0/27"), "3.12.251.153\n")
	c2.Bots[0].ID, c2.Bots[1].ID = "gbot", "mon"
	if _, err := build(context.Background(), get2, c2, s, false, now); err == nil || !strings.Contains(err.Error(), "-force") {
		t.Fatalf("shrink: %v", err)
	}
	s2, err := build(context.Background(), get2, c2, s, true, now)
	if err != nil {
		t.Fatal(err)
	}
	d := diff(s, s2)
	if len(d) != 1 || !strings.HasPrefix(d[0], "gbot: 0 networks added, 2 removed") {
		t.Fatalf("%q", d)
	}
	if diff(s, s) != nil {
		t.Fatal("diff of the same snapshot")
	}
	// a failing source fails the build
	failing := func(context.Context, string) ([]byte, error) { return nil, errors.New("down") }
	if _, err := build(context.Background(), failing, c, nil, false, now); err == nil {
		t.Fatal("download failure ignored")
	}
}

func TestRun(t *testing.T) {
	c, get := fakeVendors(t, googleJSON("66.249.66.0/27", "66.249.66.32/27"), "3.12.251.153\n")
	dir := t.TempDir()
	cat := filepath.Join(dir, "catalog.json")
	raw := fmt.Sprintf(`{"version":1,"bots":[{"id":"gbot","name":"G","category":"search","tokens":["gbot-token"],"sources":[{"url":%q,"format":"google"}]},
		{"id":"mon","name":"M","category":"monitoring","tokens":["monitor/"],"sources":[{"url":%q,"format":"plain"}]}]}`, c.Bots[0].Sources[0].URL, c.Bots[1].Sources[0].URL)
	if err := os.WriteFile(cat, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "ranges.json")
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	var so, se bytes.Buffer
	args := func(a ...string) []string { return append(a, "-catalog", cat, "-ranges", out) }
	if rc := run(args("-check"), &so, &se, get, now); rc != 1 {
		t.Fatalf("check without snapshot: %d %s %s", rc, so.String(), se.String())
	}
	if rc := run(args("-update"), &so, &se, get, now); rc != 0 {
		t.Fatalf("update: %d %s", rc, se.String())
	}
	if rc := run(args("-check"), &so, &se, get, now.Add(24*time.Hour)); rc != 0 {
		t.Fatalf("check: %d %s", rc, so.String())
	}
	so.Reset()
	if rc := run(args("-check"), &so, &se, get, now.Add(22*24*time.Hour)); rc != 1 || !strings.Contains(so.String(), "days old") {
		t.Fatalf("check of an old snapshot: %d %s", rc, so.String())
	}
	// drift
	so.Reset()
	gdrift := func(ctx context.Context, url string) ([]byte, error) {
		if strings.HasSuffix(url, "/g.json") {
			return []byte(googleJSON("66.249.66.0/27", "66.249.66.64/27")), nil
		}
		return []byte("3.12.251.153\n"), nil
	}
	if rc := run(args("-check"), &so, &se, gdrift, now); rc != 1 || !strings.Contains(so.String(), "gbot: 1 networks added, 1 removed") {
		t.Fatalf("drift: %d %s", rc, so.String())
	}
	// failures and usage
	down := func(context.Context, string) ([]byte, error) { return nil, errors.New("down") }
	if rc := run(args("-check"), &so, &se, down, now); rc != 2 {
		t.Fatalf("download failure: %d", rc)
	}
	if rc := run([]string{"-update", "-check"}, &so, &se, get, now); rc != 3 {
		t.Fatalf("usage: %d", rc)
	}
	if rc := run([]string{"-check", "-catalog", filepath.Join(dir, "missing")}, &so, &se, get, now); rc != 2 {
		t.Fatalf("missing catalogue: %d", rc)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if rc := run([]string{"-check", "-catalog", filepath.Join(dir, "bad.json")}, &so, &se, get, now); rc != 2 {
		t.Fatalf("bad catalogue: %d", rc)
	}
	// an unusable old snapshot only loses the shrink check
	if err := os.WriteFile(out, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	se.Reset()
	if rc := run(args("-update"), &so, &se, get, now); rc != 0 || !strings.Contains(se.String(), "not usable") {
		t.Fatalf("update over a broken snapshot: %d %s", rc, se.String())
	}
	if rc := run(append(args("-update"), "-ranges", filepath.Join(dir, "no", "such", "dir.json")), &so, &se, get, now); rc != 2 {
		t.Fatalf("unwritable output: %d", rc)
	}
}
