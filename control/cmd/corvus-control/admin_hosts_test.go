package main

import (
	"bytes"
	"log/slog"
	"reflect"
	"strings"
	"testing"
)

func TestAdminHosts(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		want     []string
		wantWarn []string
	}{
		{
			name: "empty",
			raw:  "",
			want: []string{"localhost", "127.0.0.1"},
		},
		{
			name: "valid hosts and ips",
			raw:  "Corvus.Example.COM, *.example.com, 203.0.113.10, 2001:db8::1, [2001:db8::2], , ",
			want: []string{"localhost", "127.0.0.1", "corvus.example.com", "*.example.com", "203.0.113.10", "2001:db8::1", "2001:db8::2"},
		},
		{
			name:     "malformed entries",
			raw:      "https://corvus.example.com, corvus.example.com:9443, 203.0.113.10:9443, corvus.example.com/, bücher.example.com, valid.example.com",
			want:     []string{"localhost", "127.0.0.1", "valid.example.com"},
			wantWarn: []string{"https://corvus.example.com", "corvus.example.com:9443", "203.0.113.10:9443", "corvus.example.com/", "bücher.example.com"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			orig := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
			defer slog.SetDefault(orig)

			got := adminHosts(tc.raw)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("adminHosts(%q) = %v, want %v", tc.raw, got, tc.want)
			}
			logs := buf.String()
			for _, w := range tc.wantWarn {
				if !strings.Contains(logs, w) {
					t.Errorf("expected warning for %q in logs:\n%s", w, logs)
				}
			}
		})
	}
}
