package acme

import (
	"strings"
	"testing"
)

// INI section lines are skipped (NPM's route53 template starts with [default]) and a
// value starting with { runs on until its braces balance.
func TestParseINI(t *testing.T) {
	kv, err := parseINI("[default]\nkey_a = one\n\njson = {\n  \"a\": \"}{\\\"\",\n  \"b\": {\"c\": 1}\n}\nkey_b='two'\n")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"key_a": "one", "key_b": "two", "json": "{\n  \"a\": \"}{\\\"\",\n  \"b\": {\"c\": 1}\n}"}
	if len(kv) != len(want) {
		t.Fatalf("got %q", kv)
	}
	for k, v := range want {
		if kv[k] != v {
			t.Fatalf("%s: got %q, want %q", k, kv[k], v)
		}
	}
	// an unbalanced value takes the rest of the text
	if kv, _ := parseINI("json = {\"a\": 1\nb = 2"); kv["json"] != "{\"a\": 1\nb = 2" || kv["b"] != "" {
		t.Fatalf("got %q", kv)
	}
	if _, err := parseINI("[default]\nnot a pair"); err == nil {
		t.Fatal("line without = accepted")
	}
	if d := jsonDepth(`{"a": "{"}`); d != 0 {
		t.Fatalf("depth %d", d)
	}
}

// A placeholder anywhere in a value is rejected, not only a value that is the placeholder.
func TestPlaceholderInsideValue(t *testing.T) {
	_, err := ParseCredentials("duckdns", "dns_duckdns_token = x"+PlaceholderToken)
	if err == nil || !strings.Contains(err.Error(), "replace the example value of dns_duckdns_token") {
		t.Fatal(err)
	}
}

func TestBareJSON(t *testing.T) {
	for in, want := range map[string]string{
		"{\"a\": 1}":         "\nk={\"a\": 1}",
		"# c\n\n {\n}":       "# c\n\nk= {\n}",
		"k2 = v\n{\"a\": 1}": "k2 = v\n{\"a\": 1}",
		"# only comments":    "# only comments",
	} {
		if got := bareJSON(in, "k"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
