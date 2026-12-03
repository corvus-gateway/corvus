package feeds

import "testing"

func TestUnescape(t *testing.T) {
	cases := map[string]string{"abc": "abc", " abc ": " abc ", `Indy\ Library`: "Indy Library", `1h4x\.com`: "1h4x.com", `a\\b`: `a\b`, `abc\`: `abc\`, `\ abc`: "abc", `abc\ `: "abc"}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			if got := unescape(in); got != want {
				t.Errorf("unescape(%q) = %q, want %q", in, got, want)
			}
		})
	}
}

func TestFirstField(t *testing.T) {
	cases := map[string]string{"1.2.3.4": "1.2.3.4", "  \t5.6.7.0/24": "5.6.7.0/24", "10.0.0.0/8\r\n": "10.0.0.0/8", "9.9.9.9 resolver": "9.9.9.9", "": "", " \t\r\n": "", "\v1.2.3.4\f5.6.7.8": "1.2.3.4"}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			if got := string(firstField([]byte(in))); got != want {
				t.Errorf("firstField(%q) = %q, want %q", in, got, want)
			}
		})
	}
}
