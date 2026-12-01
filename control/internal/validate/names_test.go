package validate

import (
	"reflect"
	"strings"
	"testing"
)

func TestDisplayName(t *testing.T) {
	const max = 10
	for _, tc := range []struct {
		name string
		in   string
		ok   bool
	}{
		{"ASCII over max", "Block bad bots", false},
		{"short name", "bots", true},
		{"Korean at max runes, more bytes", strings.Repeat("가", max), true},
		{"Japanese at max runes", strings.Repeat("あ", max), true},
		{"one rune over max", strings.Repeat("가", max+1), false},
		{"exactly max ASCII", strings.Repeat("a", max), true},
		{"empty", "", false},
		{"newline", "bad\nname", false},
		{"tab", "bad\tname", false},
		{"NUL", "bad\x00name", false},
		{"DEL", "bad\x7fname", false},
		{"invalid UTF-8", "\xff", false},
		{"invalid UTF-8 inside", "ab\xffcd", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DisplayName(tc.in, max); got != tc.ok {
				t.Fatalf("DisplayName(%q, %d) = %v, want %v", tc.in, max, got, tc.ok)
			}
		})
	}
	// The limit counts characters, not bytes: 10 Hangul syllables are 30 bytes.
	if s := strings.Repeat("가", max); len(s) != 3*max || !DisplayName(s, max) {
		t.Fatalf("%d bytes, %d runes should pass", len(s), max)
	}
}

func TestUAEntry(t *testing.T) {
	for _, tc := range []struct {
		name, in, wantErr string
	}{
		{"too short", "ab", "must be 3-256 bytes"},
		{"empty", "", "must be 3-256 bytes"},
		{"minimum", "bot", ""},
		{"exactly 256 bytes", strings.Repeat("a", MaxUAEntryLen), ""},
		{"257 bytes", strings.Repeat("a", MaxUAEntryLen+1), "must be 3-256 bytes"},
		// One Hangul syllable is 3 bytes, so it meets the byte minimum on its own.
		{"single Hangul character", "봇", ""},
		{"86 Hangul characters are 258 bytes", strings.Repeat("봇", 86), "must be 3-256 bytes"},
		{"control character", "Bad\nBot", "control characters"},
		{"NUL", "Bad\x00Bot", "control characters"},
		{"invalid UTF-8", "bot\xff", "not valid UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := UAEntry(tc.in)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("UAEntry(%q) = %v, want nil", tc.in, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("UAEntry(%q) = %v, want an error containing %q", tc.in, err, tc.wantErr)
			}
		})
	}
}

func TestNormalizeUAEntries(t *testing.T) {
	t.Run("trims, skips empty and keeps the first spelling of a duplicate", func(t *testing.T) {
		got, err := NormalizeUAEntries([]string{" AhrefsBot ", "ahrefsbot", "", "  ", "SemrushBot", "AHREFSBOT"})
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"AhrefsBot", "SemrushBot"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
	t.Run("one bad entry rejects the whole list", func(t *testing.T) {
		got, err := NormalizeUAEntries([]string{"AhrefsBot", "ab", "SemrushBot"})
		if err == nil || got != nil {
			t.Fatalf("got %q, %v; want nil and an error", got, err)
		}
		if !strings.Contains(err.Error(), `"ab"`) {
			t.Fatalf("error %q does not name the bad entry", err)
		}
	})
	t.Run("an entry is checked after trimming", func(t *testing.T) {
		if _, err := NormalizeUAEntries([]string{"  ab  "}); err == nil {
			t.Fatal("a 2-byte entry padded with spaces was accepted")
		}
	})
	for name, in := range map[string][]string{"nil": nil, "empty": {}, "only blanks": {"", "   "}} {
		t.Run(name+" gives an empty, non-nil slice", func(t *testing.T) {
			got, err := NormalizeUAEntries(in)
			if err != nil || got == nil || len(got) != 0 {
				t.Fatalf("got %#v, %v; want []string{}, nil", got, err)
			}
		})
	}
}
