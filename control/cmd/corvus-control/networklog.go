package main

import "net"

// networkLogFields builds the key/value pairs for the one-time startup line that
// shows which resolver, loopback mapping and access-queue store the gateway uses.
// It takes only addresses and modes, never credentials, so no secret can leak.
func networkLogFields(resolver, loopbackMode, hostGateway string, embedded bool, redisAddr string) []any {
	store := "external"
	addr := redisAddr
	if embedded {
		store = "built-in"
		host, port, err := net.SplitHostPort(redisAddr)
		if err == nil {
			addr = net.JoinHostPort(host, port)
		}
	}
	if hostGateway == "" {
		hostGateway = "none"
	}
	return []any{
		"resolver", resolver,
		"loopback", loopbackMode,
		"host_address", hostGateway,
		"access_queue_store", store,
		"redis_addr", addr,
	}
}
