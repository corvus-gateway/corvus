package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Bodies above the inspection limit and attack-pattern exemptions through the API: a host
// created without the setting refuses oversize bodies (taking effect with body inspection
// in block mode); an update without it keeps what is stored; upload paths and exemptions
// are stored, validated and handed to the gateway in rules.json.
func TestProxyHostBodyOversizeAndExploitExempt(t *testing.T) {
	e := newFullEnv(t)
	n := 0
	rulesFor := func(id int64) map[string]any {
		t.Helper()
		n++
		dir := filepath.Join(t.TempDir(), "render", itoa(int64(n)))
		if err := e.s.Deployer.Compiler.Render(context.Background(), e.s.Store, dir); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "rules.json"))
		if err != nil {
			t.Fatal(err)
		}
		var rj struct {
			Hosts map[string]map[string]any `json:"hosts"`
		}
		if err := json.Unmarshal(b, &rj); err != nil {
			t.Fatal(err)
		}
		return rj.Hosts[itoa(id)]
	}
	host := func(extra map[string]any) map[string]any {
		m := map[string]any{"domains": []string{"new.example.com"}, "forward_host": "app", "forward_port": 80, "body_inspection": "block"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	created := objOf(t, e.must(201, "POST", "/api/proxy-hosts", host(nil)), "proxy_host")
	hid := int64(created["id"].(float64))
	if created["body_oversize"] != "block" {
		t.Fatalf("a new host must refuse bodies above the limit: %v", created["body_oversize"])
	}
	if hj := rulesFor(hid); hj["oversize"] != "block" {
		t.Fatalf("not handed to the gateway: %v", hj)
	}

	// update without the fields: unchanged
	upd := objOf(t, e.must(200, "PUT", "/api/proxy-hosts/"+itoa(hid), host(map[string]any{"notes": "x"})), "proxy_host")
	if upd["body_oversize"] != "block" {
		t.Fatalf("update without body_oversize changed it: %v", upd["body_oversize"])
	}

	// upload paths and exemptions (normalized: trimmed, duplicates dropped)
	upd = objOf(t, e.must(200, "PUT", "/api/proxy-hosts/"+itoa(hid), host(map[string]any{
		"body_oversize_pass": []string{" /upload ", "/upload", "/api/files/"},
		"exploit_exempt": []map[string]any{
			{"category": "sqli", "path": "/search"}, {"category": "xss", "path": ""}, {"category": "sqli", "path": "/search"},
		},
	})), "proxy_host")
	if p, _ := json.Marshal(upd["body_oversize_pass"]); string(p) != `["/upload","/api/files/"]` {
		t.Fatalf("upload paths: %s", p)
	}
	if x, _ := json.Marshal(upd["exploit_exempt"]); string(x) != `[{"category":"sqli","path":"/search"},{"category":"xss","path":""}]` {
		t.Fatalf("exemptions: %s", x)
	}
	hj := rulesFor(hid)
	if p, _ := json.Marshal(hj["oversize_pass"]); string(p) != `["/upload","/api/files/"]` {
		t.Fatalf("rules.json upload paths: %s", p)
	}
	if x, _ := json.Marshal(hj["exploit_exempt"]); string(x) != `[{"c":"sqli","p":"/search"},{"c":"xss"}]` {
		t.Fatalf("rules.json exemptions: %s", x)
	}

	// explicit opt-out: as before the setting existed (nothing in rules.json)
	upd = objOf(t, e.must(200, "PUT", "/api/proxy-hosts/"+itoa(hid), host(map[string]any{"body_oversize": "pass"})), "proxy_host")
	if upd["body_oversize"] != "pass" {
		t.Fatalf("opt-out not stored: %v", upd["body_oversize"])
	}
	if hj := rulesFor(hid); hj["oversize"] != nil || hj["oversize_pass"] != nil {
		t.Fatalf("pass must render as before the setting: %v", hj)
	}

	// invalid settings are refused with the field name
	for field, v := range map[string]any{
		"body_oversize":      "maybe",
		"body_oversize_pass": []string{"upload"},
		"exploit_exempt":     []map[string]any{{"category": "nope"}},
	} {
		w, _ := e.do("PUT", "/api/proxy-hosts/"+itoa(hid), host(map[string]any{field: v}), withCookie(e.cookie), withCSRF())
		if w.Code != 422 || !strings.Contains(w.Body.String(), field) {
			t.Fatalf("%s: %d %s", field, w.Code, w.Body.String())
		}
	}
}
