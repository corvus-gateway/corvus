package validate

import (
	"slices"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

// Skip rules name the checks they leave out; other actions keep none.
func TestSkipRuleValidation(t *testing.T) {
	cond := store.Condition{Field: "http.path", Operator: "starts_with", Value: []string{"/api/"}}
	r := rule(cond)
	r.Action, r.StatusCode, r.SkipBasicAuth = "skip", 404, true
	r.Skip = []string{"challenge", "exploits:sqli", " body:react2shell ", "exploits:sqli", "body:encoded", "body:too_large"}
	if err := SecurityRule(r, nil, nil); err != nil {
		t.Fatalf("skip rule rejected: %v", err)
	}
	if want := []string{"challenge", "exploits:sqli", "body:react2shell", "body:encoded", "body:too_large"}; !slices.Equal(r.Skip, want) {
		t.Fatalf("skip = %q, want %q", r.Skip, want)
	}
	if r.StatusCode != 403 || r.SkipBasicAuth {
		t.Fatalf("skip rule status/basic auth: %+v", r)
	}
	// a whole check makes its parts redundant
	r = rule(cond)
	r.Action, r.Skip = "skip", []string{"exploits:xss", " exploits ", "body", "body:php-object"}
	if err := SecurityRule(r, nil, nil); err != nil || !slices.Equal(r.Skip, []string{"exploits", "body"}) {
		t.Fatalf("whole checks: %v %q", err, r.Skip)
	}
	for _, c := range ExploitCategories {
		r = rule(cond)
		r.Action, r.Skip = "skip", []string{"exploits:" + c}
		if err := SecurityRule(r, nil, nil); err != nil {
			t.Errorf("category %s rejected: %v", c, err)
		}
	}
	// other actions never carry skipped checks
	r = rule(cond)
	r.Action, r.Skip = "allow", []string{"challenge"}
	if err := SecurityRule(r, nil, nil); err != nil || len(r.Skip) != 0 {
		t.Fatalf("allow rule kept skip: %v %q", err, r.Skip)
	}
	bad := map[string][]string{
		"none":            nil,
		"empty":           {},
		"unknown":         {"ratelimit"},
		"challenge part":  {"challenge:x"},
		"category":        {"exploits:rce"},
		"signature":       {"body:Bad Id"},
		"empty signature": {"body:"},
		"too many":        slices.Repeat([]string{"body"}, MaxSkipFeatures+1),
		"regex error":     {"body:regex-error"},
		"anomaly":         {"challenge", "body:multipart-anomaly"},
		"unreadable":      {"body:unreadable"},
	}
	for name, list := range bad {
		r := rule(cond)
		r.Action, r.Skip = "skip", list
		err := SecurityRule(r, nil, nil)
		if err == nil {
			t.Errorf("%s accepted: %q", name, r.Skip)
		} else if !strings.Contains(err.Error(), "check") && !strings.Contains(err.Error(), "never skipped") {
			t.Errorf("%s: unexpected error %v", name, err)
		}
	}
}
