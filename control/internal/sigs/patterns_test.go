package sigs

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// re2 compiles a bundle signature with Go's regexp (RE2). The gateway runs them with
// PCRE; the signatures keep to the syntax both read the same way. Options: i and m map
// to RE2 flags, j and o are PCRE-only (JIT, compile once).
func re2(t *testing.T, s Signature) *regexp.Regexp {
	t.Helper()
	flags := ""
	for _, o := range s.Options {
		if o == 'i' || o == 'm' {
			flags += string(o)
		}
	}
	p := s.Pattern
	if flags != "" {
		p = "(?" + flags + ")" + p
	}
	re, err := regexp.Compile(p)
	if err != nil {
		t.Fatalf("%s: %v", s.ID, err)
	}
	return re
}

func signature(t *testing.T, id string) Signature {
	t.Helper()
	b, err := parse(defaultBundle)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range b.Signatures {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no signature %q", id)
	return Signature{}
}

// Log4Shell lookups, nested ones included: "jndi" assembled from other lookups.
func TestLog4ShellSignature(t *testing.T) {
	re := re2(t, signature(t, "log4shell"))
	for _, s := range []string{
		"${jndi:ldap://x/a}",
		"${JNDI:rmi://x}",
		"${j${k8s:k5:-ND}i:ldap://x}",
		"${${lower:j}ndi:ldap://x}",
		"${${::-j}${::-n}${::-d}${::-i}:ldap://x}",
		"${jn${date:}di:ldap://x}",
		"${${env:BARFOO:-j}ndi:ldap://x}",
		"${base64:JHtqbmRpOmxkYXA6Ly94fQ==}",
		"x\n${j${upper:n}di:x}",
	} {
		if !re.MatchString(s) {
			t.Errorf("not matched: %q", s)
		}
	}
	for _, s := range []string{
		"${HOME}", "${HOME:-/root}", "price ${10}", "${user.name} and ${x}",
		"`${a ? `${b}` : c}`", "${a} ${b}", "$x{y}", "{\"a\":\"${b}\"}",
	} {
		if re.MatchString(s) {
			t.Errorf("matched ordinary text: %q", s)
		}
	}
}

// The gateway's built-in signature list (used until corvus-control hands it the bundle)
// is the default bundle's.
func TestGatewayBuiltinSignaturesMatchBundle(t *testing.T) {
	src, err := os.ReadFile("../../../gateway/lua/corvus/body.lua")
	if err != nil {
		t.Skip("gateway sources not available:", err)
	}
	b, err := parse(defaultBundle)
	if err != nil {
		t.Fatal(err)
	}
	entry := regexp.MustCompile(`\{\s*"([a-z0-9-]+)",\s*\[=\[(.*?)\]=\],\s*"([a-z]*)",?\s*\}`)
	lua := map[string]Signature{}
	for _, m := range entry.FindAllStringSubmatch(string(src), -1) {
		lua[m[1]] = Signature{ID: m[1], Pattern: m[2], Options: m[3]}
	}
	if len(lua) != len(b.Signatures) {
		t.Fatalf("gateway has %d built-in signatures, the bundle %d", len(lua), len(b.Signatures))
	}
	for _, s := range b.Signatures {
		l, ok := lua[s.ID]
		if !ok || l.Pattern != s.Pattern || l.Options != s.Options {
			t.Errorf("%s differs:\n lua    %q %q\n bundle %q %q", s.ID, l.Pattern, l.Options, s.Pattern, s.Options)
		}
	}
	if !strings.Contains(string(src), "local SIGNATURES = {") {
		t.Fatal("signature table not found")
	}
}
