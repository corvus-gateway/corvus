package main

// networkLogFields builds the key/value pairs for the one-time startup line that
// shows which resolver, loopback mapping and access-queue store the gateway uses.
// It takes only addresses and modes, never credentials, so no secret can leak.
func networkLogFields(resolver, loopbackMode, hostGateway string, embedded bool, redisAddr string) []any {
	store := "external"
	if embedded {
		store = "built-in"
	}
	if hostGateway == "" {
		hostGateway = "none"
	}
	// Only "container" changes the meaning of loopback; every other value (and
	// the default) means the Docker host.
	if loopbackMode != "container" {
		loopbackMode = "host"
	}
	return []any{
		"resolver", resolver,
		"loopback", loopbackMode,
		"host_address", hostGateway,
		"access_queue_store", store,
		"redis_addr", redisAddr,
	}
}
