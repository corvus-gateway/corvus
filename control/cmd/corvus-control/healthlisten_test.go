package main

import "testing"

// CORVUS_HEALTH_LISTEN: empty is off; a bad value is logged and leaves it off.
func TestHealthListen(t *testing.T) {
	for _, c := range []struct {
		raw  string
		addr string
		port int
	}{
		{"", "", 0},
		{"  ", "", 0},
		{":9200", ":9200", 9200},
		{"9200", ":9200", 9200},
		{"127.0.0.1:9200", "127.0.0.1:9200", 9200},
		{"[::1]:9201", "[::1]:9201", 9201},
		{" :9200 ", ":9200", 9200},
		{"localhost", "", 0},
		{":0", "", 0},
		{":70000", "", 0},
		{"host:port", "", 0},
		{"1.2.3.4:9200:1", "", 0},
	} {
		addr, port := healthListen(c.raw)
		if addr != c.addr || port != c.port {
			t.Errorf("%q: %q %d, want %q %d", c.raw, addr, port, c.addr, c.port)
		}
	}
}
