package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// captureLog sends slog output to a buffer for the rest of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &out
}

// checkWarning asserts whether the captured log holds a warning and, if so, that it
// names the variable, the value, the default and the accepted words.
func checkWarning(t *testing.T, log, key, value, def, accepted string, wantWarn bool) {
	t.Helper()
	warned := strings.Contains(log, "level=WARN")
	if warned != wantWarn {
		t.Fatalf("%s=%q warning = %v, want %v; log: %q", key, value, warned, wantWarn, log)
	}
	if !wantWarn {
		return
	}
	if n := strings.Count(log, "level=WARN"); n != 1 {
		t.Errorf("%s=%q logged %d warnings, want 1; log: %q", key, value, n, log)
	}
	for _, want := range []string{"key=" + key, "value=" + value, "default=" + def, `accepted="` + accepted + `"`} {
		if !strings.Contains(log, want) {
			t.Errorf("warning %q does not contain %q", log, want)
		}
	}
}

// CORVUS_GEOIP: only "off" (any case) turns the downloads off. Other values keep them
// on, as before; an unknown one only adds a warning.
func TestGeoipDisabled(t *testing.T) {
	for _, tc := range []struct {
		value    string
		want     bool
		wantWarn bool
	}{
		{value: "", want: false},
		{value: "on", want: false},
		{value: "ON", want: false},
		{value: "off", want: true},
		{value: "Off", want: true},
		{value: " off ", want: true}, // env trims spaces
		{value: "false", want: false, wantWarn: true},
		{value: "0", want: false, wantWarn: true},
		{value: "no", want: false, wantWarn: true},
		{value: "disabled", want: false, wantWarn: true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("CORVUS_GEOIP", tc.value)
			out := captureLog(t)
			if got := geoipDisabled(); got != tc.want {
				t.Errorf("CORVUS_GEOIP=%q: disabled = %v, want %v", tc.value, got, tc.want)
			}
			checkWarning(t, out.String(), "CORVUS_GEOIP", strings.TrimSpace(tc.value), "on", "on or off", tc.wantWarn)
		})
	}
}

// CORVUS_LOOPBACK stays case-sensitive: only "container" changes anything, and
// "Container" still means the default "host", now with a warning.
func TestLoopbackMode(t *testing.T) {
	for _, tc := range []struct {
		value    string
		want     string
		wantWarn bool
	}{
		{value: "", want: "host"},
		{value: "host", want: "host"},
		{value: "container", want: "container"},
		{value: " container ", want: "container"}, // env trims spaces
		{value: "Container", want: "Container", wantWarn: true},
		{value: "CONTAINER", want: "CONTAINER", wantWarn: true},
		{value: "self", want: "self", wantWarn: true},
		{value: "Host", want: "Host", wantWarn: true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("CORVUS_LOOPBACK", tc.value)
			out := captureLog(t)
			if got := loopbackMode(); got != tc.want {
				t.Errorf("CORVUS_LOOPBACK=%q: mode = %q, want %q", tc.value, got, tc.want)
			}
			checkWarning(t, out.String(), "CORVUS_LOOPBACK", strings.TrimSpace(tc.value), "host", "host or container", tc.wantWarn)
		})
	}
}

// CORVUS_IPV6: every value keeps its old meaning (unknown words mean "auto"); an
// unknown one only adds a warning.
func TestIPv6SettingsWarning(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	for _, tc := range []struct {
		mode             string
		avail            func() bool
		listen, resolver bool
		wantWarn         bool
	}{
		{mode: "", avail: yes, listen: true},
		{mode: "auto", avail: no},
		{mode: "Auto", avail: yes, listen: true},
		{mode: "on", avail: no, listen: true, resolver: true},
		{mode: "YES", avail: no, listen: true, resolver: true},
		{mode: "true", avail: no, listen: true, resolver: true},
		{mode: "off", avail: yes},
		{mode: "No", avail: yes},
		{mode: "0", avail: yes},
		{mode: "enabled", avail: yes, listen: true, wantWarn: true},
		{mode: "ipv4", avail: yes, listen: true, wantWarn: true},
		{mode: "disabled", avail: no, wantWarn: true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			out := captureLog(t)
			l, r := ipv6Settings(tc.mode, tc.avail)
			if l != tc.listen || r != tc.resolver {
				t.Errorf("%q: got listen=%v resolver=%v, want listen=%v resolver=%v", tc.mode, l, r, tc.listen, tc.resolver)
			}
			checkWarning(t, out.String(), "CORVUS_IPV6", tc.mode, "auto", "auto, on/1/true/yes or off/0/false/no", tc.wantWarn)
		})
	}
}
