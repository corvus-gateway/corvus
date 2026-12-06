package validate

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

func TestDomain(t *testing.T) {
	good := []string{"example.com", "a.b.example.co.kr", "*.example.com", "localhost", "xn--9t4b11yi5a.com"}
	bad := []string{"", "example..com", "-a.com", "a-.com", "exa mple.com", "*.*.com", "a.com;", "a.com\n", "$host", "a.com}"}
	for _, d := range good {
		if !Domain(d) {
			t.Errorf("expected valid: %q", d)
		}
	}
	for _, d := range bad {
		if Domain(d) {
			t.Errorf("expected invalid: %q", d)
		}
	}
}

func TestHostDomains(t *testing.T) {
	names := func(n int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, fmt.Sprintf("site%d.example.com", i))
		}
		return out
	}
	for _, tc := range []struct {
		name  string
		in    []string
		want  []string
		codes []string
	}{
		{"trims, lower-cases, drops blanks and duplicates", []string{" A.example.com ", "a.example.com", "", " ", "B.example.com"}, []string{"a.example.com", "b.example.com"}, nil},
		{"invalid name stays in the list", []string{"exa mple.com", "ok.example.com"}, []string{"exa mple.com", "ok.example.com"}, []string{"invalid_domain"}},
		{"no name left is required", []string{"", " "}, nil, []string{"required"}},
		{"fifty names are allowed", names(50), names(50), nil},
		{"fifty-one names are too many", names(51), names(51), []string{"too_many"}},
		{"the limit counts names after duplicates are removed", append(names(50), names(50)...), names(50), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errs Errors
			got := hostDomains(&errs, tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("domains = %q, want %q", got, tc.want)
			}
			var codes []string
			for _, e := range errs {
				if e.Field != "domains" {
					t.Errorf("error on field %q, want domains", e.Field)
				}
				codes = append(codes, e.Code)
			}
			if !reflect.DeepEqual(codes, tc.codes) {
				t.Errorf("codes = %q, want %q", codes, tc.codes)
			}
		})
	}
}

func TestSchemePortPathHints(t *testing.T) {
	cert := int64(1)
	for _, tc := range []struct {
		value, field, code, hint string
	}{
		{"http://10.0.0.5", "forward_host", "invalid", "without http:// or https://"},
		{"app:8080", "forward_host", "invalid", "without a port"},
		{"app/x", "forward_host", "invalid", "without a path"},
		{"::1", "forward_host", "ipv6_unsupported", ""},
	} {
		var errs Errors
		forwardHost(&errs, "forward_host", tc.value)
		checkHint(t, "forward host "+tc.value, errs, "forward_host", tc.code, tc.hint)

		st := store.Stream{IncomingPort: 5432, TCP: true, ForwardHost: tc.value, ForwardPort: 5432, CertificateID: &cert}
		checkHint(t, "stream "+tc.value, streamErrs(t, &st), "forward_host", tc.code, tc.hint)
	}
	for _, tc := range []struct {
		value, code, hint string
	}{
		{"https://example.com", "invalid_domain", "without http:// or https://"},
		{"example.com:8443", "invalid_domain", "without a port"},
		{"example.com/x", "invalid_domain", "without a path"},
		{"exa mple.com", "invalid_domain", ""},
	} {
		var errs Errors
		hostDomains(&errs, []string{tc.value})
		checkHint(t, "domain "+tc.value, errs, "domains", tc.code, tc.hint)
	}
}

func streamErrs(t *testing.T, st *store.Stream) Errors {
	t.Helper()
	var errs Errors
	if err := Stream(st); err != nil && !errors.As(err, &errs) {
		t.Fatalf("unexpected error type: %v", err)
	}
	return errs
}

func checkHint(t *testing.T, name string, errs Errors, field, code, hint string) {
	t.Helper()
	if len(errs) != 1 || errs[0].Field != field || errs[0].Code != code {
		t.Errorf("%s: errors %+v, want one %s %s", name, errs, field, code)
		return
	}
	if msg := errs[0].Message; hint == "" {
		if strings.Contains(msg, "without") {
			t.Errorf("%s: generic message expected, got %q", name, msg)
		}
	} else if !strings.Contains(msg, hint) {
		t.Errorf("%s: message %q does not contain %q", name, msg, hint)
	}
}

func validHost() store.ProxyHost {
	return store.ProxyHost{Domains: []string{"Shop.Example.com", "shop.example.com", " "}, ForwardHost: "app", ForwardPort: 8080, Enabled: true}
}

func TestProxyHostNormalizes(t *testing.T) {
	h := validHost()
	if err := ProxyHost(&h); err != nil {
		t.Fatal(err)
	}
	if len(h.Domains) != 1 || h.Domains[0] != "shop.example.com" || h.ForwardScheme != "http" || h.WaitroomPath != "/" {
		t.Fatalf("not normalized: %+v", h)
	}
}

func TestProxyHostLimits(t *testing.T) {
	n := func(v int) *int { return &v }
	for _, tc := range []struct {
		upload, timeout *int
		field           string
	}{
		{nil, nil, ""},
		{n(0), n(1), ""},
		{n(MaxUploadMB), n(MaxUpstreamTimeoutS), ""},
		{n(-1), nil, "max_upload_mb"},
		{n(MaxUploadMB + 1), nil, "max_upload_mb"},
		{nil, n(0), "upstream_timeout_s"},
		{nil, n(MaxUpstreamTimeoutS + 1), "upstream_timeout_s"},
	} {
		h := validHost()
		h.MaxUploadMB, h.UpstreamTimeoutS = tc.upload, tc.timeout
		err := ProxyHost(&h)
		if tc.field == "" {
			if err != nil {
				t.Errorf("%v/%v: %v", tc.upload, tc.timeout, err)
			}
			continue
		}
		if fe, ok := err.(Errors); !ok || len(fe) != 1 || fe[0].Field != tc.field {
			t.Errorf("expected a %s error, got %v", tc.field, err)
		}
	}
}

func TestProxyHostSecurityHeaders(t *testing.T) {
	h := validHost()
	if err := ProxyHost(&h); err != nil || h.SecurityHeaders != "off" {
		t.Fatalf("default: %q %v", h.SecurityHeaders, err)
	}
	for _, v := range []string{"off", "basic", "strict"} {
		h := validHost()
		h.SecurityHeaders = v
		if err := ProxyHost(&h); err != nil || h.SecurityHeaders != v {
			t.Errorf("%s: %q %v", v, h.SecurityHeaders, err)
		}
	}
	for _, v := range []string{"STRICT", "on", `basic")`, "strict; }"} {
		h := validHost()
		h.SecurityHeaders = v
		err := ProxyHost(&h)
		if fe, ok := err.(Errors); !ok || len(fe) != 1 || fe[0].Field != "security_headers" {
			t.Errorf("%q: expected a security_headers error, got %v", v, err)
		}
	}
}

func TestProxyHostRejectsInjection(t *testing.T) {
	cases := map[string]func(h *store.ProxyHost){
		"upstream injection": func(h *store.ProxyHost) { h.ForwardHost = "app;\n include /etc/passwd" },
		"bad port":           func(h *store.ProxyHost) { h.ForwardPort = 70000 },
		"bad scheme":         func(h *store.ProxyHost) { h.ForwardScheme = "gopher" },
		"path injection":     func(h *store.ProxyHost) { h.WaitroomPath = "/a { }" },
		"reserved path":      func(h *store.ProxyHost) { h.WaitroomPath = "/__corvus/x" },
		"redirect w/o cert":  func(h *store.ProxyHost) { h.SSLForced = true },
		"escape server":      func(h *store.ProxyHost) { h.AdvancedConfig = "} server { listen 1;" },
	}
	for name, mut := range cases {
		h := validHost()
		mut(&h)
		if err := ProxyHost(&h); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestAdvancedConfig(t *testing.T) {
	ok := []string{"", "location /api { proxy_read_timeout 300s; }", "add_header X-A \"}\";", "# } comment\nclient_max_body_size 1m;"}
	bad := []string{"}", "location / {", "add_header X \"unterminated;", "} {"}
	for _, s := range ok {
		if err := AdvancedConfig(s); err != nil {
			t.Errorf("expected ok %q: %v", s, err)
		}
	}
	for _, s := range bad {
		if AdvancedConfig(s) == nil {
			t.Errorf("expected error %q", s)
		}
	}
	if !HasRootLocation("  location / {\n return 200; }") || HasRootLocation("location /api {}") {
		t.Error("HasRootLocation")
	}
}

func TestWaitroom(t *testing.T) {
	w := store.Waitroom{Name: "Event", Capacity: 500, ActiveTTL: 120, GrantTTL: 30, QueueTTL: 120, Refresh: 15, FailMode: "open"}
	if err := Waitroom(&w); err != nil || w.Name != "event" {
		t.Fatalf("valid room rejected: %v", err)
	}
	w.Refresh = 100
	if Waitroom(&w) == nil {
		t.Error("refresh > active_ttl/2 accepted")
	}
	w.Refresh, w.Name = 15, "bad_name"
	if Waitroom(&w) == nil {
		t.Error("bad name accepted")
	}
}

func TestAdvancedConfigSecurity(t *testing.T) {
	bad := map[string]string{
		"hash inside token hides brace": "add_header X a#b }",
		"lua code execution":            "content_by_lua_block { ngx.say(os.getenv('CORVUS_WR_SECRET')) }",
		"lua file":                      "access_by_lua_file /tmp/x.lua;",
		"include arbitrary file":        "include /etc/passwd;",
		"env":                           "env CORVUS_WR_SECRET;",
		"alias to secrets":              "location /x { alias /data/secrets/; }",
		"root at filesystem root":       "location /x { root /; }",
		"quoted alias":                  `location /x { alias "/etc/"; }`,
		"escape server via quote trick": `add_header "X" "a"; } server { listen 1; `,
		"missing semicolon":             "proxy_read_timeout 30s",
		"unterminated variable":         "set $a ${b;",
		"directive hidden in ${...}":    "default_type ${; content_by_lua_block { ngx.exit(200) } add_header A b;",
		"spaces in ${...}":              "set $a ${b c};",
	}
	for name, cfg := range bad {
		if AdvancedConfig(cfg) == nil {
			t.Errorf("%s: accepted %q", name, cfg)
		}
	}
	good := []string{
		"set $a ${host}_x;",
		"location /static/ { root /var/www/site; }",
		"proxy_set_header X-Foo ${host}bar;",
		`add_header Content-Security-Policy "default-src 'self'; img-src * data:";`,
		"client_max_body_size 20m; # comment with } brace",
		`location ~* \.(png|jpg)$ { expires 7d; }`,
	}
	for _, cfg := range good {
		if err := AdvancedConfig(cfg); err != nil {
			t.Errorf("rejected %q: %v", cfg, err)
		}
	}
}
