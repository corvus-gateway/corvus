package feeds

import "testing"

func TestUnescape(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"no backslash", "abc", "abc"},
		{"no backslash is not trimmed", " abc ", " abc "},
		{"escaped space", `Indy\ Library`, "Indy Library"},
		{"escaped dot", `1h4x\.com`, "1h4x.com"},
		{"escaped backslash", `a\\b`, `a\b`},
		{"lone trailing backslash kept", `abc\`, `abc\`},
		{"escaped leading space trimmed after unescaping", `\ abc`, "abc"},
		{"escaped trailing space trimmed after unescaping", `abc\ `, "abc"},
		{"empty", "", ""},
	}
	for _, c := range cases {
		if got := unescape(c.in); got != c.want {
			t.Errorf("%s: unescape(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestFirstField(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"single word", "1.2.3.4", "1.2.3.4"},
		{"leading spaces and tab", "  \t5.6.7.0/24", "5.6.7.0/24"},
		{"CRLF line", "10.0.0.0/8\r\n", "10.0.0.0/8"},
		{"comment after a space", "9.9.9.9 resolver", "9.9.9.9"},
		{"empty", "", ""},
		{"whitespace only", " \t\r\n", ""},
		{"vertical tab and form feed", "\v1.2.3.4\f5.6.7.8", "1.2.3.4"},
	}
	for _, c := range cases {
		if got := string(firstField([]byte(c.in))); got != c.want {
			t.Errorf("%s: firstField(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
	line := []byte(" 1.2.3.4 x")
	got := firstField(line)
	if len(got) > 0 && &got[0] != &line[1] {
		t.Errorf("firstField copied its input instead of returning a sub-slice")
	}
}
