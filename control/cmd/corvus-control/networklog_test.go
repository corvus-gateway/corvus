package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestGatewayNetworkLogLine(t *testing.T) {
	t.Setenv("CORVUS_REDIS_PASSWORD", "SENTINEL-MUST-NOT-APPEAR")
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	slog.Info("gateway network", networkLogFields("127.0.0.11", "host", "172.17.0.1", true, "127.0.0.1:6379")...)

	line := out.String()
	if !strings.Contains(line, "level=INFO") || !strings.Contains(line, "msg=\"gateway network\"") {
		t.Errorf("not an INFO gateway network line: %q", line)
	}
	for _, want := range []string{"resolver=127.0.0.11", "loopback=host", "host_address=172.17.0.1",
		"access_queue_store=built-in", "redis_addr=127.0.0.1:6379"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %q", want, line)
		}
	}
	if strings.Contains(line, "SENTINEL-MUST-NOT-APPEAR") {
		t.Errorf("password leaked into the log line: %q", line)
	}
}

func TestNetworkLogFieldsModes(t *testing.T) {
	for _, tc := range []struct {
		name                                           string
		loopback, gateway, redisAddr                   string
		embedded                                       bool
		wantLoopback, wantGateway, wantStore, wantAddr string
	}{
		{"built-in host mode", "host", "172.17.0.1", "127.0.0.1:6379", true, "host", "172.17.0.1", "built-in", "127.0.0.1:6379"},
		{"container loopback", "container", "", "127.0.0.1:6379", true, "container", "none", "built-in", "127.0.0.1:6379"},
		{"unknown loopback means host", "custom", "10.0.0.1", "redis.internal:6379", false, "host", "10.0.0.1", "external", "redis.internal:6379"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := networkLogFields("r", tc.loopback, tc.gateway, tc.embedded, tc.redisAddr)
			m := map[string]any{}
			for i := 0; i+1 < len(got); i += 2 {
				m[got[i].(string)] = got[i+1]
			}
			if m["loopback"] != tc.wantLoopback || m["host_address"] != tc.wantGateway ||
				m["access_queue_store"] != tc.wantStore || m["redis_addr"] != tc.wantAddr {
				t.Errorf("got %v", m)
			}
			if len(got) != 10 {
				t.Errorf("want 5 key/value pairs, got %d", len(got))
			}
		})
	}
}
