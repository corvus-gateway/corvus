package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestNetworkLogFields(t *testing.T) {
	for _, tc := range []struct {
		name                                   string
		resolver, loopback, gateway, redisAddr string
		embedded                               bool
		wantStore, wantAddr, wantGateway       string
	}{
		{"built-in resolver", "127.0.0.11", "host", "172.17.0.1", "127.0.0.1:6379", true, "built-in", "127.0.0.1:6379", "172.17.0.1"},
		{"container loopback has no host address", "10.0.0.2", "container", "", "127.0.0.1:6380", true, "built-in", "127.0.0.1:6380", "none"},
		{"external redis", "192.168.1.1", "host", "", "redis.internal:6379", false, "external", "redis.internal:6379", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := networkLogFields(tc.resolver, tc.loopback, tc.gateway, tc.embedded, tc.redisAddr)
			m := map[string]any{}
			for i := 0; i+1 < len(got); i += 2 {
				m[got[i].(string)] = got[i+1]
			}
			if m["resolver"] != tc.resolver || m["loopback"] != tc.loopback {
				t.Errorf("resolver/loopback: got %v", m)
			}
			if m["host_address"] != tc.wantGateway || m["access_queue_store"] != tc.wantStore || m["redis_addr"] != tc.wantAddr {
				t.Errorf("addresses/store: got %v", m)
			}
			// No secret may appear, even if one were passed in as an address.
			joined := ""
			for _, v := range got {
				joined += reflect.ValueOf(v).String()
			}
			if strings.Contains(strings.ToLower(joined), "password") {
				t.Errorf("log fields mention a password: %q", joined)
			}
		})
	}
}

func TestNetworkLogFieldsNoPasswordLeak(t *testing.T) {
	// The helper signature has no credential argument at all; this test pins that
	// the emitted keys are exactly the five documented ones.
	got := networkLogFields("r", "host", "g", true, "127.0.0.1:6379")
	if len(got) != 10 {
		t.Fatalf("want 5 key/value pairs, got %d", len(got))
	}
	want := []string{"resolver", "loopback", "host_address", "access_queue_store", "redis_addr"}
	for i, key := range want {
		if got[i*2] != key {
			t.Errorf("key %d = %v, want %s", i, got[i*2], key)
		}
	}
}
