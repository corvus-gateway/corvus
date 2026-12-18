package sigs

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// tReq is a request as the gateway presents it to rule conditions: the fields below are
// derived the way corvus/args.lua derives them (decoded once, PHP-style argument names),
// so the templates can be checked against encoded and renamed variants of an attack.
type tReq struct {
	method, path, query, ctype, body string
}

// decodeOnce mirrors args.decode: "+" is a space, %XX a byte, other "%" kept.
func decodeOnce(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func parseArgs(s string) map[string][]string {
	m := map[string][]string{}
	for _, pair := range strings.Split(s, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		if n := validate.ArgName(decodeOnce(k)); n != "" {
			m[n] = append(m[n], decodeOnce(v))
		}
	}
	return m
}

func (r tReq) values(c store.Condition) ([]string, bool) {
	switch c.Field {
	case "http.method":
		return []string{r.method}, true
	case "http.path", "http.path_normalized":
		return []string{r.path}, true
	case "http.query":
		return []string{r.query}, true
	case "http.query_decoded":
		return []string{decodeOnce(r.query)}, true
	case "http.query_arg":
		v, ok := parseArgs(r.query)[c.Name]
		return v, ok
	case "http.body": // corvus/body.lua: form values decoded (twice, for double encoding)
		if r.ctype == "application/x-www-form-urlencoded" {
			return []string{decodeOnce(decodeOnce(r.body))}, true
		}
		return []string{r.body}, true
	case "http.body_arg":
		if r.ctype != "application/x-www-form-urlencoded" {
			return nil, false
		}
		v, ok := parseArgs(r.body)[c.Name]
		return v, ok
	}
	return nil, false
}

func (r tReq) test(t *testing.T, c store.Condition) bool {
	if c.Field == "ip.src" { // the client is never in the exempt list here
		return c.Operator == "not_in"
	}
	vals, ok := r.values(c)
	if c.Operator == "exists" {
		return ok
	}
	if !ok {
		return false
	}
	for _, v := range vals {
		w := append([]string(nil), c.Value...)
		if c.CI {
			v = strings.ToLower(v)
			for i := range w {
				w[i] = strings.ToLower(w[i])
			}
		}
		hit := false
		switch c.Operator {
		case "in":
			for _, x := range w {
				hit = hit || v == x
			}
		case "contains":
			hit = strings.Contains(v, w[0])
		case "starts_with":
			hit = strings.HasPrefix(v, w[0])
		case "matches":
			p := w[0]
			if c.CI {
				p = "(?i)" + p
			}
			hit = regexp.MustCompile(p).MatchString(v)
		default:
			t.Fatalf("operator %s not covered by this test", c.Operator)
		}
		if hit {
			return true
		}
	}
	return false
}

func templateMatches(t *testing.T, tpl Template, r tReq) bool {
	for _, g := range tpl.Groups {
		all := true
		for _, c := range g {
			if !r.test(t, c) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// The virtual patches must hold against the ways the application still reads the
// attack: percent-encoding, PHP name mangling ("." and " " become "_") and the same
// parameter in a form body.
func TestTemplatesCatchEncodedVariants(t *testing.T) {
	b, err := parse(defaultBundle)
	if err != nil {
		t.Fatal(err)
	}
	tpls := map[string]Template{}
	for _, tp := range b.Templates {
		// rules are stored as validated (argument names normalised)
		r := tp.Rule("block", 403, "all", nil, 1)
		if err := validate.SecurityRule(&r, nil, nil); err != nil {
			t.Fatalf("%s: %v", tp.ID, err)
		}
		tp.Groups = r.Expression.Groups
		tpls[tp.ID] = tp
	}
	form := "application/x-www-form-urlencoded"
	cases := []struct {
		tpl  string
		req  tReq
		want bool
	}{
		{"wp2shell", tReq{method: "POST", path: "/", query: "rest_route=/batch/v1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", query: "rest_route=/%62atch/v1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", query: "rest%5Froute=/batch/v1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", query: "rest.route=/batch/v1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", query: "rest+route=%2Fbatch%2Fv1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", query: "REST_ROUTE=//Batch//v1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", query: "x=1&rest_route=/wp/v2&rest_route=/batch/v1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", ctype: form, body: "rest_route=/batch/v1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/", ctype: form, body: "rest.route=%2Fbatch%2Fv1"}, true},
		{"wp2shell", tReq{method: "POST", path: "/wp-json/batch/v1"}, true},
		{"wp2shell", tReq{method: "GET", path: "/", query: "rest_route=/wp/v2/posts"}, false},
		{"wp2shell", tReq{method: "GET", path: "/", query: "s=batch/v1"}, false},

		{"wordpress-lfi-pearcmd", tReq{method: "GET", path: "/", query: "page_id=1&pagename=..%2f..%2fpearcmd"}, true},
		{"wordpress-lfi-pearcmd", tReq{method: "GET", path: "/", query: "lang=../../usr/local/lib/php/pearcm%64"}, true},
		{"wordpress-lfi-pearcmd", tReq{method: "GET", path: "/", query: "page.name=%2e%2e/x"}, false}, // PHP: page_name
		{"wordpress-lfi-pearcmd", tReq{method: "GET", path: "/", query: "pagename=%252e%252e/x"}, true},
		{"wordpress-lfi-pearcmd", tReq{method: "POST", path: "/", ctype: form, body: "pagename=%2e%2e%2fx"}, true},
		{"wordpress-lfi-pearcmd", tReq{method: "GET", path: "/", query: "pagename=about-us"}, false},
		// peclcmd.php includes pearcmd.php; the include can be named in a POST body while
		// pearcmd reads its arguments from the query string
		{"wordpress-lfi-pearcmd", tReq{method: "GET", path: "/", query: "f=/usr/local/lib/php/peclcmd.php&+config-create+/"}, true},
		{"wordpress-lfi-pearcmd", tReq{method: "POST", path: "/", query: "+config-create+/", ctype: form, body: "file=%2Fusr%2Flocal%2Flib%2Fphp%2Fpearcmd.php"}, true},
		{"wordpress-lfi-pearcmd", tReq{method: "GET", path: "/usr/local/lib/php/peclcmd.php"}, true},

		{"craft-cms-transform", tReq{method: "POST", path: "/index.php", query: "p=admin/actions/assets/generate-transform"}, true},
		{"craft-cms-transform", tReq{method: "POST", path: "/index.php", query: "p=admin/actions/assets/generate%2Dtransform"}, true},
		{"craft-cms-transform", tReq{method: "POST", path: "/index.php", ctype: form, body: "action=assets/generate%2dtransform"}, true},
		{"craft-cms-transform", tReq{method: "POST", path: "/actions/assets/generate-transform"}, true},
		{"craft-cms-transform", tReq{method: "GET", path: "/index.php", query: "p=actions/assets/generate-transform"}, false},

		{"wp-plugin-gutenkit-hunk", tReq{method: "POST", path: "/", query: "rest.route=/gutenkit/v1/install-active-plugin"}, true},
		{"wp-plugin-gutenkit-hunk", tReq{method: "POST", path: "/", ctype: form, body: "rest_route=%2Fhc%2Fv1%2Fthemehunk-import"}, true},

		{"php-cgi-argument-injection", tReq{method: "GET", path: "/", query: "%ADd+allow_url_include%3d1"}, true},
		{"php-cgi-argument-injection", tReq{method: "GET", path: "/", query: "-d+allow%5furl%5finclude%3d1"}, true},
		{"php-cgi-argument-injection", tReq{method: "GET", path: "/", query: "q=%EA%B5%AD%EC%96%B4"}, false},
		{"php-cgi-argument-injection", tReq{method: "GET", path: "/", query: "%AD-define+x"}, true}, // --define
	}
	for _, c := range cases {
		tp, ok := tpls[c.tpl]
		if !ok {
			t.Fatalf("template %s missing", c.tpl)
		}
		if got := templateMatches(t, tp, c.req); got != c.want {
			t.Errorf("%s: %+v matched=%v, want %v", c.tpl, c.req, got, c.want)
		}
	}
}
