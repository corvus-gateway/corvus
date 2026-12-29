package traffic

import (
	"math"
	"net/netip"
	"sort"
	"strconv"
	"testing"
)

var ingestBenchLine = []byte("c1\t1766970000.123\tbench-plain.test\tGET\t200\t12\t0.001\t127.0.0.1\t-\t\t\t\t\t\t\t/\t\t\t\t\t\t0123456789abcdef0123456789abcdef\t\t\t\n")

func TestFastParsersAndHistIndex(t *testing.T) {
	for _, s := range []string{"0", "1", "200", "0.001", "1766970000.123", "12.345678901", "1e-3", "-1.5", ".", "12345678901234567890"} {
		got, gotErr := parseFloat([]byte(s))
		want, wantErr := strconv.ParseFloat(s, 64)
		if (gotErr != nil) != (wantErr != nil) {
			t.Errorf("parseFloat(%q) err=%v, wantErr=%v", s, gotErr, wantErr)
			continue
		}
		if wantErr == nil && math.Abs(got-want) > math.Abs(want)*1e-15 {
			t.Errorf("parseFloat(%q) = %.17g, want %.17g", s, got, want)
		}
	}
	for _, s := range []string{"0", "200", "404", "999999999", "1000000000", "-1", "abc"} {
		got, ok := parseInt([]byte(s))
		want, err := strconv.Atoi(s)
		if ok != (err == nil) || (ok && got != want) {
			t.Errorf("parseInt(%q) = (%d,%v), want (%d,%v)", s, got, ok, want, err == nil)
		}
	}
	for _, s := range []string{"0", "123456789012", "999999999999999999", "1234567890123456789", "-5", "x"} {
		got, ok := parseInt64([]byte(s))
		want, err := strconv.ParseInt(s, 10, 64)
		if ok != (err == nil) || (ok && got != want) {
			t.Errorf("parseInt64(%q) = (%d,%v), want (%d,%v)", s, got, ok, want, err == nil)
		}
	}
	for _, ip := range []string{"0.0.0.0", "127.0.0.1", "192.168.1.255", "255.255.255.255", "01.2.3.4", "1.2.3.256", "1..2.3", "1.2.3", "::1", "::ffff:127.0.0.1", "1.2.3.4 ", ""} {
		a, err := netip.ParseAddr(ip)
		want := err == nil && a.Is4() && a.String() == ip
		if got := isPlainIPv4(ip); got != want {
			t.Errorf("isPlainIPv4(%q) = %v, want %v", ip, got, want)
		}
	}
	for _, ms := range []float64{0, 0.1, 0.5, 1, 2, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000, 60000} {
		if got, want := histIndex(ms), sort.SearchFloat64s(latBounds[:], ms); got != want {
			t.Errorf("histIndex(%v) = %d, want %d", ms, got, want)
		}
	}
}

func BenchmarkIngestBatch(b *testing.B) {
	var batch []byte
	for i := 0; i < 100; i++ {
		batch = append(batch, ingestBenchLine...)
	}
	c := New()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Ingest(batch)
	}
}
