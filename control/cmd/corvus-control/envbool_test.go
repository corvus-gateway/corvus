package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// envBool must not change what turns a setting on or off. An unrecognised
// value only adds a startup warning naming the variable, the value, the
// default and the accepted values.
func TestEnvBool(t *testing.T) {
	const key = "CORVUS_TEST_BOOL"
	for _, tc := range []struct {
		value    string
		def      bool
		want     bool
		wantWarn bool
	}{
		{value: "true", def: false, want: true},
		{value: "1", def: false, want: true},
		{value: "FALSE", def: true, want: false},
		{value: "0", def: true, want: false},
		{value: "", def: true, want: true},
		{value: " true ", def: false, want: true}, // env trims spaces
		{value: "off", def: true, want: true, wantWarn: true},
		{value: "yes", def: false, want: false, wantWarn: true},
		{value: "enabled", def: true, want: true, wantWarn: true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv(key, tc.value)

			var out bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
			t.Cleanup(func() { slog.SetDefault(previous) })

			if got := envBool(key, tc.def); got != tc.want {
				t.Errorf("envBool(%q, %v) = %v, want %v", tc.value, tc.def, got, tc.want)
			}
			warned := strings.Contains(out.String(), "level=WARN")
			if warned != tc.wantWarn {
				t.Errorf("envBool(%q) warning = %v, want %v; log: %q", tc.value, warned, tc.wantWarn, out.String())
			}
		})
	}
}

func TestEnvBoolWarningFields(t *testing.T) {
	const key = "CORVUS_TEST_BOOL_WARN"
	t.Setenv(key, "off")

	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	if got := envBool(key, true); !got {
		t.Fatalf("envBool returned %v, want the default true", got)
	}
	line := out.String()
	for _, want := range []string{"level=WARN", "key=" + key, "value=off", "default=true", "accepted=\"true/false or 1/0\""} {
		if !strings.Contains(line, want) {
			t.Errorf("warning %q does not contain %q", line, want)
		}
	}
}
