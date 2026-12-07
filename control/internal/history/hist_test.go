package history

import (
	"bytes"
	"math"
	"testing"

	"corvus/control/internal/traffic"
)

func TestHistRoundTrip(t *testing.T) {
	var row traffic.CoarseRow
	for i := range row.Hist {
		row.Hist[i] = uint32(i)
	}
	row.Hist[len(row.Hist)-1] = math.MaxUint32

	blob := encodeHist(row)
	if got, want := len(blob), 4*len(row.Hist); got != want {
		t.Fatalf("encoded length = %d, want %d", got, want)
	}
	var decoded traffic.CoarseRow
	decodeHist(blob, &decoded)
	if decoded.Hist != row.Hist {
		t.Errorf("decoded histogram = %v, want %v", decoded.Hist, row.Hist)
	}
}

func TestEncodeHistLittleEndian(t *testing.T) {
	var row traffic.CoarseRow
	row.Hist[0] = 1
	blob := encodeHist(row)
	if len(blob) < 4 {
		t.Fatalf("encoded histogram is too short: %d bytes", len(blob))
	}
	if got, want := blob[:4], []byte{1, 0, 0, 0}; !bytes.Equal(got, want) {
		t.Errorf("first encoded counter = % x, want % x", got, want)
	}
}

func TestDecodeHistBlobLengths(t *testing.T) {
	var row traffic.CoarseRow
	short := []byte{7, 0, 0, 0, 9, 0, 0, 0}
	wantShort := [len(row.Hist)]uint32{7, 9}

	wantExtra := wantShort
	wantExtra[len(row.Hist)-1] = 11
	extra := make([]byte, 4*len(row.Hist)+4)
	copy(extra, short)
	extra[4*(len(row.Hist)-1)] = 11
	extra[4*len(row.Hist)] = 13

	for _, tt := range []struct {
		name string
		blob []byte
		want [len(row.Hist)]uint32
	}{
		{name: "nil"},
		{name: "empty", blob: []byte{}},
		{name: "two counters", blob: short, want: wantShort},
		{name: "partial third counter", blob: append(short, 0xab, 0xcd), want: wantShort},
		{name: "extra counter", blob: extra, want: wantExtra},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var decoded traffic.CoarseRow
			decodeHist(tt.blob, &decoded)
			if decoded.Hist != tt.want {
				t.Errorf("decoded histogram = %v, want %v", decoded.Hist, tt.want)
			}
		})
	}
}
