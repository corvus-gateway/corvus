package validate

import (
	"reflect"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

func TestBodyStateCondition(t *testing.T) {
	c := store.Condition{Field: "http.body_state", Operator: "in", Value: []string{"Too_Large", " uninspectable "}}
	if err := condition(&c, nil); err != nil || !reflect.DeepEqual(c.Value, []string{"too_large", "uninspectable"}) {
		t.Fatalf("valid states: %v %v", c.Value, err)
	}
	for _, bad := range []store.Condition{
		{Field: "http.body_state", Operator: "in", Value: []string{"partial"}},
		{Field: "http.body_state", Operator: "contains", Value: []string{"too_large"}},
		{Field: "http.body_state", Operator: "exists"},
	} {
		if err := condition(&bad, nil); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestBodyOversizeAndExploitExempt(t *testing.T) {
	base := func() store.ProxyHost {
		return store.ProxyHost{Domains: []string{"a.example.com"}, ForwardHost: "app", ForwardPort: 80}
	}
	h := base()
	if err := ProxyHost(&h); err != nil {
		t.Fatal(err)
	}
	if h.BodyOversize != store.BodyOversizePass || h.BodyOversizePassPaths == nil || h.ExploitExempt == nil {
		t.Fatalf("defaults: %q %v %v", h.BodyOversize, h.BodyOversizePassPaths, h.ExploitExempt)
	}

	h = base()
	h.BodyOversize = "block"
	h.BodyOversizePassPaths = []string{"/upload", " /upload ", "", "/api/v1/files"}
	h.ExploitExempt = []store.ExploitExemption{{Category: "sqli", Path: "/search"}, {Category: " xss "}, {Category: "sqli", Path: "/search"}}
	if err := ProxyHost(&h); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.BodyOversizePassPaths, []string{"/upload", "/api/v1/files"}) {
		t.Fatalf("paths: %v", h.BodyOversizePassPaths)
	}
	if !reflect.DeepEqual(h.ExploitExempt, []store.ExploitExemption{{Category: "sqli", Path: "/search"}, {Category: "xss"}}) {
		t.Fatalf("exemptions: %v", h.ExploitExempt)
	}

	for name, mod := range map[string]func(*store.ProxyHost){
		"body_oversize":      func(h *store.ProxyHost) { h.BodyOversize = "refuse" },
		"body_oversize_pass": func(h *store.ProxyHost) { h.BodyOversizePassPaths = []string{"upload"} },
		"exploit_exempt":     func(h *store.ProxyHost) { h.ExploitExempt = []store.ExploitExemption{{Category: "all"}} },
	} {
		h := base()
		mod(&h)
		if err := ProxyHost(&h); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, p := range []string{"/__corvus/x", "/a//b", "/a/../b", "/a b"} {
		h := base()
		h.ExploitExempt = []store.ExploitExemption{{Category: "sqli", Path: p}}
		if err := ProxyHost(&h); err == nil {
			t.Fatalf("path %q accepted", p)
		}
	}
	h = base()
	h.BodyOversizePassPaths = make([]string, MaxOversizePassPaths+1)
	if err := ProxyHost(&h); err == nil {
		t.Fatal("too many upload paths accepted")
	}
}
