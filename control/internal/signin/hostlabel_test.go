package signin

import (
	"testing"

	"corvus/control/internal/store"
)

func TestHostLabel(t *testing.T) {
	two := []string{"example.com", "photos.example.com"}
	cases := []struct {
		name    string
		in      string
		domains []string
		want    string
	}{
		{"exact match on the second domain", "photos.example.com", two, "photos.example.com"},
		{"case and surrounding spaces", " Photos.Example.com ", two, "photos.example.com"},
		{"name not in the list falls back to the first domain", "other.example.com", two, "example.com"},
		{"empty name falls back to the first domain", "", two, "example.com"},
		{"nil domains", "photos.example.com", nil, "corvus"},
		{"empty domains", "photos.example.com", []string{}, "corvus"},
	}
	for _, c := range cases {
		h := &store.ProxyHost{Domains: c.domains}
		if got := hostLabel(c.in, h); got != c.want {
			t.Errorf("%s: hostLabel(%q, %q) = %q, want %q", c.name, c.in, c.domains, got, c.want)
		}
	}
}
