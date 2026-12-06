package api

import (
	"math"
	"testing"
)

// The metrics writer builds the Prometheus text format by hand, so the shape of
// its output is the contract scrapers read. These tests pin the three pieces
// that had no unit test of their own: family, sample and escapeLabel.

func TestPromWriterFamily(t *testing.T) {
	var p promWriter
	p.family("corvus_build_info", "gauge", "Corvus build information (always 1).")

	want := "# HELP corvus_build_info Corvus build information (always 1).\n" +
		"# TYPE corvus_build_info gauge\n"
	if got := p.b.String(); got != want {
		t.Errorf("family output = %q, want %q", got, want)
	}
}

func TestPromWriterFamilyCounter(t *testing.T) {
	var p promWriter
	p.family("corvus_requests_total", "counter", "Requests seen by the gateway.")

	want := "# HELP corvus_requests_total Requests seen by the gateway.\n" +
		"# TYPE corvus_requests_total counter\n"
	if got := p.b.String(); got != want {
		t.Errorf("family output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleNoLabels(t *testing.T) {
	var p promWriter
	p.sample("corvus_gateway_up", 1)

	// No braces at all when there are no labels.
	want := "corvus_gateway_up 1\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleOneLabel(t *testing.T) {
	var p promWriter
	p.sample("corvus_build_info", 1, "version", "v1.9.2")

	want := `corvus_build_info{version="v1.9.2"} 1` + "\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleMultipleLabels(t *testing.T) {
	var p promWriter
	p.sample("corvus_requests_total", 42, "host", "example.com", "class", "2xx")

	// The comma goes between pairs, not before the first or after the last.
	want := `corvus_requests_total{host="example.com",class="2xx"} 42` + "\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleThreeLabels(t *testing.T) {
	var p promWriter
	p.sample("m", 0, "a", "1", "b", "2", "c", "3")

	want := `m{a="1",b="2",c="3"} 0` + "\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleDropsUnpairedLabelName(t *testing.T) {
	var p promWriter
	// An odd number of strings leaves the last name with no value. The writer
	// currently omits it. This pins the present behaviour, as asked in #630.
	p.sample("m", 1, "a", "1", "orphan")

	want := `m{a="1"} 1` + "\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleOnlyUnpairedLabel(t *testing.T) {
	var p promWriter
	// A single string is a name with no value. The writer currently emits empty
	// braces for it. This test pins that behaviour rather than endorsing it:
	// issue #630 is about documenting the writer as it is today.
	p.sample("m", 1, "orphan")

	want := "m{} 1\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleEscapesLabelValues(t *testing.T) {
	var p promWriter
	p.sample("m", 1, "path", `C:\tmp\a"b`+"\n"+`end`)

	want := `m{path="C:\\tmp\\a\"b\nend"} 1` + "\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}

func TestPromWriterSampleFormatsValues(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{0, "m 0\n"},
		{1, "m 1\n"},
		{-1, "m -1\n"},
		{42, "m 42\n"},
		{1.5, "m 1.5\n"},
		{1e100, "m 1e+100\n"},
		{math.Inf(1), "m +Inf\n"},
		{math.Inf(-1), "m -Inf\n"},
		{math.NaN(), "m NaN\n"},
	}
	for _, c := range cases {
		var p promWriter
		p.sample("m", c.value)
		if got := p.b.String(); got != c.want {
			t.Errorf("sample(%v) = %q, want %q", c.value, got, c.want)
		}
	}
}

func TestEscapeLabel(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"plain", "plain"},
		{"", ""},
		{`back\slash`, `back\\slash`},
		{`say "hi"`, `say \"hi\"`},
		{"two\nlines", `two\nlines`},
		{"\n", `\n`},
		{`\`, `\\`},
		{`"`, `\"`},
		// A literal backslash-n in the input is an escaped backslash plus an n,
		// not a newline.
		{`\n`, `\\n`},
		// All three escaped characters together in one value.
		{`a\b"c` + "\n", `a\\b\"c\n`},
	}
	for _, c := range cases {
		if got := escapeLabel(c.in); got != c.want {
			t.Errorf("escapeLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestEscapeLabelLeavesOtherBytes(t *testing.T) {
	// Prometheus only requires backslash, double quote and newline to be
	// escaped. Tab and carriage return stay as they are.
	const in = "a\tb\rc"
	if got := escapeLabel(in); got != in {
		t.Errorf("escapeLabel(%q) = %q, want it unchanged", in, got)
	}
}

func TestPromWriterRoundTripThroughSample(t *testing.T) {
	// End to end: a label value with every escaped character goes through
	// sample and comes out in the form a scraper can read back.
	var p promWriter
	p.sample("corvus_requests_total", 7, "host", "a\"b\\c\nd", "class", "5xx")

	want := `corvus_requests_total{host="a\"b\\c\nd",class="5xx"} 7` + "\n"
	if got := p.b.String(); got != want {
		t.Errorf("sample output = %q, want %q", got, want)
	}
}
