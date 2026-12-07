package ipset

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

// TestParseHeader pins the header decoder as it is today. ParseHeader is
// called by Dir.Open on every lookup and by read on every full check, but had
// no direct test of its format checks or the 2^40 count limit.
//
// The limit is inclusive: a count of 2^40 is accepted, anything above is not.
// It matters because Header.Size() computes 64 + N4*8 + N6*32 in int64: a
// count such as 2^61 would wrap that sum back down to 64, letting a bare
// 64-byte file pass Dir.Open's size check.
func TestParseHeader(t *testing.T) {
	var payload [32]byte
	for i := range payload {
		payload[i] = byte(i)
	}

	valid := header(0, 0, payload[:])
	validCounts := header(3, 5, payload[:])

	makeCounts := func(n4, n6 uint64) []byte {
		b := make([]byte, HeaderSize)
		copy(b, Magic)
		binary.LittleEndian.PutUint32(b[8:], Version)
		binary.LittleEndian.PutUint64(b[16:], n4)
		binary.LittleEndian.PutUint64(b[24:], n6)
		return b
	}

	versionZero := bytes.Clone(valid)
	binary.LittleEndian.PutUint32(versionZero[8:], 0)

	cases := []struct {
		name string
		b    []byte
		want Header
		err  error
	}{
		{"empty", nil, Header{}, ErrFormat},
		{"short", valid[:HeaderSize-1], Header{}, ErrFormat},
		{"wrong magic", func() []byte {
			b := bytes.Clone(valid)
			b[0] = 'X'
			return b
		}(), Header{}, ErrFormat},
		{"version 0", versionZero, Header{}, ErrFormat},
		{"valid header", valid, Header{Payload: payload}, nil},
		{"valid header followed by extra bytes", append(bytes.Clone(validCounts), 1, 2, 3), Header{N4: 3, N6: 5, Payload: payload}, nil},
		{"N4 at limit 2^40 accepted", makeCounts(1<<40, 0), Header{N4: 1 << 40}, nil},
		{"N6 at limit 2^40 accepted", makeCounts(0, 1<<40), Header{N6: 1 << 40}, nil},
		{"N4 above limit", makeCounts(1<<40+1, 0), Header{}, ErrSize},
		{"N6 above limit", makeCounts(0, 1<<40+1), Header{}, ErrSize},
		{"N6 MaxUint64", makeCounts(0, math.MaxUint64), Header{}, ErrSize},
		{"N4 2^61 wraps Size", makeCounts(1<<61, 0), Header{}, ErrSize},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseHeader(c.b)
			if !errors.Is(err, c.err) {
				t.Fatalf("error = %v, want %v", err, c.err)
			}
			if c.err != nil {
				return
			}
			if got.N4 != c.want.N4 || got.N6 != c.want.N6 {
				t.Errorf("counts = %d/%d, want %d/%d", got.N4, got.N6, c.want.N4, c.want.N6)
			}
			if got.Payload != c.want.Payload {
				t.Errorf("payload = %x, want %x", got.Payload, c.want.Payload)
			}
		})
	}
}

// TestReadRejectsCountAboveLimit checks the same bound through the file
// reader: a header claiming 2^40+1 v4 ranges must fail before any payload is
// read, so a bare 64-byte file cannot pass Dir.Open's size check.
func TestReadRejectsCountAboveLimit(t *testing.T) {
	b := make([]byte, HeaderSize)
	copy(b, Magic)
	binary.LittleEndian.PutUint32(b[8:], Version)
	binary.LittleEndian.PutUint64(b[16:], 1<<40+1)

	if _, _, err := Read(bytes.NewReader(b)); !errors.Is(err, ErrSize) {
		t.Errorf("Read error = %v, want ErrSize", err)
	}
}
