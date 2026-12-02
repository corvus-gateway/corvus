package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, name, body string) string {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUpstreamAddr(t *testing.T) {
	hosts := StaticHosts(write(t, "hosts", "127.0.0.1 localhost\n::1 localhost ip6-localhost\n172.17.0.1 host.docker.internal # extra_hosts\n"))
	cases := []struct{ in, gw, want string }{
		{"127.0.0.1", "172.18.0.1", "172.18.0.1"}, // loopback = Docker host
		{"localhost", "172.18.0.1", "172.18.0.1"},
		{"::1", "172.18.0.1", "172.18.0.1"},
		{"127.0.0.1", "", "127.0.0.1"}, // host networking: loopback already is the host
		{"host.docker.internal", "", "172.17.0.1"},
		{"xoshop-web", "172.18.0.1", "xoshop-web"}, // container names are resolved by Docker DNS
		{"10.3.2.39", "172.18.0.1", "10.3.2.39"},
		{"fd00::5", "", "[fd00::5]"},
	}
	for _, c := range cases {
		if got := upstreamAddr(c.in, hosts, c.gw); got != c.want {
			t.Errorf("upstreamAddr(%q, gw=%q) = %q, want %q", c.in, c.gw, got, c.want)
		}
	}
}

func TestHostGateway(t *testing.T) {
	bridgeDev := write(t, "dev", "Inter-|\n lo: 0 0\n eth0: 0 0\n")
	hostDev := write(t, "dev", "Inter-|\n lo: 0 0\n docker0: 0 0\n ens3: 0 0\n")
	route := write(t, "route", "Iface\tDestination\tGateway\tFlags\neth0\t00000000\t010012AC\t0003\neth0\t000012AC\t00000000\t0001\n")
	noHosts := write(t, "hosts", "127.0.0.1 localhost\n")
	if gw := HostGateway(noHosts, bridgeDev, route); gw != "172.18.0.1" {
		t.Fatalf("bridge network: got %q", gw)
	}
	if gw := HostGateway(write(t, "hosts", "172.17.0.1 host.docker.internal\n"), bridgeDev, route); gw != "172.17.0.1" {
		t.Fatalf("extra_hosts should win: got %q", gw)
	}
	if gw := HostGateway(noHosts, hostDev, route); gw != "" {
		t.Fatalf("host networking: got %q", gw)
	}
	// a gateway field that is not hex is skipped, lower-case hex is read
	odd := write(t, "route", "Iface\tDestination\tGateway\tFlags\neth0\t00000000\t0100zzAC\t0003\neth0\t00000000\t010013ac\t0003\n")
	if gw := HostGateway(noHosts, bridgeDev, odd); gw != "172.19.0.1" {
		t.Fatalf("malformed default route: got %q", gw)
	}
}

// ForwardAddr maps a forward host like the rendered configuration.
func TestForwardAddr(t *testing.T) {
	c := &Compiler{}
	if got := c.ForwardAddr("app"); got != "app" {
		t.Errorf("no mapping: %q", got)
	}
	c.Hosts = func() map[string]string { return map[string]string{"nas.extra": "10.0.0.9", "self": "127.0.0.1"} }
	c.HostGateway = func() string { return "172.17.0.1" }
	for in, want := range map[string]string{"NAS.extra": "10.0.0.9", "localhost": "172.17.0.1", "self": "172.17.0.1", "app": "app", "10.0.0.5": "10.0.0.5"} {
		if got := c.ForwardAddr(in); got != want {
			t.Errorf("ForwardAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsLoopback(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost":         true,
		"LOCALHOST":         true,
		"app.localhost":     true,
		"127.0.0.1":         true,
		"127.1.2.3":         true,
		"::1":               true,
		"[::1]":             true,
		"0.0.0.0":           true,
		"0.1.2.3":           true, // 0.0.0.0/8 reaches this machine too
		"::":                true,
		"10.0.0.5":          false,
		"172.18.0.1":        false,
		"2001:db8::1":       false,
		"example.com":       false,
		"localhost.example": false,
		"mylocalhost":       false,
		"":                  false,
	} {
		if got := isLoopback(host); got != want {
			t.Errorf("isLoopback(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestHostGatewayEdgeCases(t *testing.T) {
	noDev := filepath.Join(t.TempDir(), "missing-dev")
	noHosts := write(t, "hosts", "127.0.0.1 localhost\n")
	bridgeDev := write(t, "dev", "Inter-|\n lo: 0 0\n eth0: 0 0\n")
	route := func(body string) string { return write(t, "route", "Iface\tDestination\tGateway\tFlags\n"+body) }

	if gw := HostGateway(noHosts, bridgeDev, filepath.Join(t.TempDir(), "missing-route")); gw != "" {
		t.Errorf("no route file: got %q", gw)
	}
	if gw := HostGateway(noHosts, noDev, route("eth0\t00000000\t010012AC\t0003\n")); gw != "172.18.0.1" {
		t.Errorf("missing /proc/net/dev must not mean host networking: got %q", gw)
	}
	if gw := HostGateway(noHosts, bridgeDev, route("")); gw != "" {
		t.Errorf("no default route: got %q", gw)
	}
	if gw := HostGateway(noHosts, bridgeDev, route("eth0\t000012AC\t00000000\t0001\n")); gw != "" {
		t.Errorf("only a non-default route: got %q", gw)
	}
	if gw := HostGateway(noHosts, bridgeDev, route("eth0\t00000000\t00000000\t0001\n")); gw != "" {
		t.Errorf("a default route with gateway 0.0.0.0: got %q", gw)
	}
	if gw := HostGateway(noHosts, bridgeDev, route("eth0\t00000000\t0100\t0003\n")); gw != "" {
		t.Errorf("a gateway that is not 8 hex digits: got %q", gw)
	}
	if gw := HostGateway(noHosts, bridgeDev, route("eth0\t00000000\t00000000\t0001\neth1\t00000000\t0101A8C0\t0003\n")); gw != "192.168.1.1" {
		t.Errorf("the first default route with a gateway should be used: got %q", gw)
	}
	if gw := HostGateway(noHosts, bridgeDev, route("short line\neth0\t00000000\t010012AC\t0003\n")); gw != "172.18.0.1" {
		t.Errorf("a malformed line should be skipped: got %q", gw)
	}
}
