package acme

import "testing"

func TestSameNames(t *testing.T) {
	cases := []struct {
		name string
		a, b []string
		want bool
	}{
		{"same", []string{"a.example.com"}, []string{"a.example.com"}, true},
		{"order", []string{"a.example.com", "b.example.com"}, []string{"b.example.com", "a.example.com"}, true},
		{"case", []string{"Shop.Example.com"}, []string{"shop.example.com"}, true},
		{"length", []string{"a.example.com"}, []string{"a.example.com", "b.example.com"}, false},
		{"different", []string{"a.example.com", "b.example.com"}, []string{"a.example.com", "c.example.com"}, false},
		{"wildcard", []string{"*.example.com"}, []string{"example.com"}, false},
		{"nil", nil, nil, true}, {"empty", []string{}, []string{}, true}, {"nil-empty", nil, []string{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameNames(tc.a, tc.b); got != tc.want {
				t.Errorf("sameNames(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}
