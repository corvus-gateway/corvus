package acme

import "testing"

func TestSameNames(t *testing.T) {
	cases := []struct {
		a, b []string
		want bool
	}{
		{[]string{"a.example.com", "b.example.com"}, []string{"a.example.com", "b.example.com"}, true},
		{[]string{"a.example.com", "b.example.com"}, []string{"b.example.com", "a.example.com"}, true},
		{[]string{"Shop.Example.com"}, []string{"shop.example.com"}, true},
		{[]string{"a.example.com"}, []string{"a.example.com", "b.example.com"}, false},
		{[]string{"a.example.com", "b.example.com"}, []string{"a.example.com"}, false},
		{[]string{"a.example.com", "b.example.com"}, []string{"a.example.com", "c.example.com"}, false},
		{[]string{"*.example.com"}, []string{"example.com"}, false},
		{nil, nil, true},
		{[]string{}, []string{}, true},
		{nil, []string{}, true},
		{[]string{}, nil, true},
	}
	for _, c := range cases {
		if got := sameNames(c.a, c.b); got != c.want {
			t.Errorf("sameNames(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
