package main

import (
	"strings"
	"testing"
)

const redisMaxMemoryAccepted = "a number of bytes with an optional unit: b, k, kb, m, mb, g or gb, such as 256mb; 0 means no limit"

// CORVUS_REDIS_MAXMEMORY: digits with an optional unit (b, k, kb, m, mb, g, gb, in any case)
// and a byte count that fits in 64 bits. Zero means no limit.
func TestRedisMaxMemoryBytes(t *testing.T) {
	for _, c := range []struct {
		raw   string
		bytes uint64
		ok    bool
	}{
		{"0", 0, true},
		{"0mb", 0, true},
		{"4096", 4096, true},
		{"1b", 1, true},
		{"1k", 1000, true},
		{"1K", 1000, true},
		{"1kb", 1024, true},
		{"2m", 2000000, true},
		{"256mb", 256 << 20, true},
		{"256MB", 256 << 20, true},
		{"1g", 1000000000, true},
		{"1GB", 1 << 30, true},
		{"17179869183gb", 17179869183 << 30, true},
		{"18446744073709551615", ^uint64(0), true},
		{strings.Repeat("0", 127), 0, true},
		{strings.Repeat("0", 128), 0, false},
		{"", 0, false},
		{"mb", 0, false},
		{"256 mb", 0, false},
		{"1.5gb", 0, false},
		{"-1", 0, false},
		{"+5", 0, false},
		{"0x10", 0, false},
		{"1e3", 0, false},
		{"256tb", 0, false},
		{"256mbx", 0, false},
		{"abc", 0, false},
		{"1Kb", 0, false},
		{"1K", 0, false},
		{"18446744073709551616", 0, false},
		{"18446744073709551615k", 0, false},
		{"17179869184gb", 0, false},
	} {
		n, ok := parseRedisMaxMemory(c.raw)
		if ok != c.ok || n != c.bytes {
			t.Errorf("%q: got %d ok=%v, want %d ok=%v", c.raw, n, ok, c.bytes, c.ok)
		}
	}
}

// The value passed to Valkey: a valid value is kept as written (trimmed), empty is the default,
// and an invalid value is the default with a warning that names the variable, the value, the
// default and the accepted forms. A valid value and an empty one log nothing.
func TestRedisMaxMemoryValue(t *testing.T) {
	for _, c := range []struct {
		raw     string
		want    string
		warning bool
	}{
		{"", "256mb", false},
		{"   ", "256mb", false},
		{"256mb", "256mb", false},
		{" 512M ", "512M", false},
		{"0", "0", false},
		{"0mb", "0mb", false},
		{"1GB", "1GB", false},
		{"1K", "1K", false},
		{strings.Repeat("0", 127), strings.Repeat("0", 127), false},
		{strings.Repeat("0", 128), "256mb", true},
		{"18446744073709551616", "256mb", true},
		{"17179869184gb", "256mb", true},
		{"mb", "256mb", true},
		{"1Kb", "256mb", true},
	} {
		log := captureLog(t)
		if got := redisMaxMemory(c.raw); got != c.want {
			t.Errorf("%q: got %q, want %q", c.raw, got, c.want)
		}
		checkWarning(t, log.String(), "CORVUS_REDIS_MAXMEMORY", c.raw, "256mb", redisMaxMemoryAccepted, c.warning)
	}
}

// A value with a space is quoted by the log handler, so its warning is checked quoted.
func TestRedisMaxMemoryWarningFields(t *testing.T) {
	log := captureLog(t)
	if got := redisMaxMemory("256 mb"); got != "256mb" {
		t.Fatalf("got %q, want 256mb", got)
	}
	checkWarning(t, log.String(), "CORVUS_REDIS_MAXMEMORY", `"256 mb"`, "256mb", redisMaxMemoryAccepted, true)
}
