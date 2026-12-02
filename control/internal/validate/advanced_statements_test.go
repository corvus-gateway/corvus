package validate

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

func TestAdvancedStatements(t *testing.T) {
	walk := func(s string) ([]string, error) {
		var got []string
		err := AdvancedStatements(s, func(tok []string, depth int, block bool) error {
			got = append(got, fmt.Sprintf("%d %v %s", depth, block, strings.Join(tok, "|")))
			return nil
		})
		return got, err
	}
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"gzip off; location / { return 200; }", []string{"0 false gzip|off", "0 true location|/", "1 false return|200"}},
		{`location "/" { }`, []string{"0 true location|/"}},
		// '#' and a quote only start a comment or a string at a token start
		{"set $x a#b; gzip off;", []string{"0 false set|$x|a#b", "0 false gzip|off"}},
		{`set $x a"b; gzip off;`, []string{`0 false set|$x|a"b`, "0 false gzip|off"}},
		{"# gzip off;\ngzip on; # trailing { \n", []string{"0 false gzip|on"}},
		{"add_header X \"a\nlocation / {\nb\";", []string{"0 false add_header|X|a\nlocation / {\nb"}},
		{"if ($a) { location /b { gzip off; } }\ngzip on;", []string{"0 true if|($a)", "1 true location|/b", "2 false gzip|off", "0 false gzip|on"}},
		{`return 200 a\;b;`, []string{"0 false return|200|a;b"}},
	} {
		got, err := walk(c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q (%v), want %q", c.in, got, err, c.want)
		}
	}

	// a syntax error is reported after the statements before it
	for in, want := range map[string]int{"gzip off; }": 1, "gzip off; add_header X \"a;": 1, "gzip off; gzip on": 1, "a; b { c;": 3, "a ${x y}; b;": 0} {
		if got, err := walk(in); err == nil || len(got) != want {
			t.Errorf("%q: got %q (%v), want %d statements and an error", in, got, err, want)
		}
	}

	// an error from the callback stops the walk and comes back unchanged
	stop, n := fmt.Errorf("stop"), 0
	if err := AdvancedStatements("a; b; c;", func([]string, int, bool) error { n++; return stop }); err != stop || n != 1 {
		t.Errorf("callback error: got %v after %d calls", err, n)
	}
}

func TestHasRootLocationCases(t *testing.T) {
	for in, want := range map[string]bool{
		"":                                     false,
		"location / { return 200; }":           true,
		"  location / {\n return 200;\n}":      true,
		"location /{ return 200; }":            true,
		"location\n/\n{ return 200; }":         true,
		"gzip off; location / { return 200; }": true,
		`location "/" { return 200; }`:         true,
		`location '/' { return 200; }`:         true,
		"location /api { } location / { }":     true,
		"location /api { return 200; }":        false,
		// a modifier is not a root location: the default location is still generated
		"location = / { return 200; }":  false,
		"location ^~ / { return 200; }": false,
		"location ~ / { return 200; }":  false,
		// only the snippet's own level counts
		"location /api {\nlocation / { return 200; }\n}": false,
		"if ($a) {\nlocation / { return 200; }\n}":       false,
		// text that only looks like a location
		"# location / {\ngzip off;":                     false,
		"gzip off; # location / {":                      false,
		"add_header X \"a\nlocation / {\nb\";":          false,
		"add_header X 'location / {';":                  false,
		"set $x a#b; location / { return 200; }":        true,
		"set $x \"a\"; # c\nlocation / { return 200; }": true,
		"location_x / { }":                              false,
	} {
		if got := HasRootLocation(in); got != want {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
}

func TestNestedLocationInLocationSnippet(t *testing.T) {
	for in, rejected := range map[string]bool{
		"":                                      false,
		"proxy_read_timeout 5s;":                false,
		"location /x { return 200; }":           true,
		"gzip off; location /x { return 200; }": true,
		`location "/x" { return 200; }`:         true,
		`"location" /x { return 200; }`:         true,
		"set $x a#b; location /x { }":           true,
		"if ($a) { location /x { } }":           true,
		"location = / { return 200; }":          true,
		// the word alone, as a value or in a comment, is no location block
		"# location /x { }\ngzip off;":            false,
		"add_header X \"a\nlocation /x {\nb\";":   false,
		"add_header location /x;":                 false,
		"set $location 1; location_x 1;":          false,
		"if ($a) { set $x a#b; add_header X y; }": false,
	} {
		l := store.Location{Path: "/a", ForwardHost: "10.0.0.1", ForwardPort: 80, AdvancedConfig: in}
		err := Location(&l)
		if got := err != nil && strings.Contains(err.Error(), "location blocks are not allowed"); got != rejected {
			t.Errorf("%q: rejected=%v (%v), want %v", in, got, err, rejected)
		}
	}
}
