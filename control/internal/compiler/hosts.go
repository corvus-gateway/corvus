package compiler

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"corvus/control/internal/store"
)

// StaticHosts reads a hosts file (normally /etc/hosts) into name → IP.
//
// The gateway resolves forward hosts at request time through a DNS resolver, which
// doesn't see entries that only exist in /etc/hosts — such as Docker's extra_hosts
// (host.docker.internal:host-gateway). Such names are replaced by their address when
// the configuration is rendered. IPv4 addresses win over IPv6; the first entry wins.
func StaticHosts(path string) map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	v4, v6 := map[string]string{}, map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ip := net.ParseIP(fields[0])
		if ip == nil {
			continue
		}
		dst := v6
		if ip.To4() != nil {
			dst = v4
		}
		for _, name := range fields[1:] {
			name = strings.ToLower(name)
			if _, ok := dst[name]; !ok {
				dst[name] = ip.String()
			}
		}
	}
	for name, ip := range v6 {
		if _, ok := v4[name]; !ok {
			v4[name] = ip
		}
	}
	return v4
}

// upstreamAddr returns the address nginx should use for a forward host. Loopback
// (127.0.0.1, localhost, ::1) means the Docker host and becomes hostGW when it is set;
// a name from hosts becomes its address; anything else (container names, IPs, DNS names)
// is used as is. IPv6 is bracketed.
func upstreamAddr(host string, hosts map[string]string, hostGW string) string {
	if hostGW != "" && isLoopback(host) {
		return hostGW
	}
	if ip, ok := hosts[strings.ToLower(host)]; ok {
		host = ip
		if hostGW != "" && isLoopback(host) {
			return hostGW
		}
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return "[" + host + "]"
	}
	return host
}

// ForwardAddr returns the address the gateway uses for a forward host, with the same
// mapping as the rendered configuration (static hosts, loopback → Docker host).
func (c *Compiler) ForwardAddr(host string) string {
	var static map[string]string
	if c.Hosts != nil {
		static = c.Hosts()
	}
	hostGW := ""
	if c.HostGateway != nil {
		hostGW = c.HostGateway()
	}
	return upstreamAddr(host, static, hostGW)
}

// ConsoleTarget reports whether a forward target is the admin console itself (see
// consoleAddr): its port on loopback, on the Docker host, or on this container.
func (c *Compiler) ConsoleTarget(host string, port int) bool {
	hostGW := ""
	if c.HostGateway != nil {
		hostGW = c.HostGateway()
	}
	return c.P.AdminPort > 0 && port == c.P.AdminPort && consoleAddr(host, c.ForwardAddr(host), hostGW, c.self())
}

// VerifyName is the name a verified HTTPS backend's certificate must be issued for, as
// in the rendered configuration (target.TLSName): the host's setting, else the forward
// host as entered when it is a name, else the address the gateway connects to.
func (c *Compiler) VerifyName(b store.BackendTLS, host string) string {
	if b.Name != "" {
		return b.Name
	}
	if !isIP(host) && !isLoopback(host) {
		return host
	}
	return strings.Trim(c.ForwardAddr(host), "[]")
}

// isIP reports whether an upstream address (IPv6 bracketed) is an IP literal.
func isIP(addr string) bool {
	return net.ParseIP(strings.TrimSuffix(strings.TrimPrefix(addr, "["), "]")) != nil
}

// InternalTarget reports why a forward target (an upstreamAddr result) may not be used:
// on loopback inside the container, these ports are Corvus's own unauthenticated
// services (the gateway status/ban endpoints, the ACME challenge server, the access-
// queue store). "" = allowed.
func (p Paths) InternalTarget(addr string, port int) string {
	if !isLoopback(addr) {
		return ""
	}
	for _, r := range []struct {
		port int
		what string
	}{{p.StatusPort, "gateway status"}, {p.ACMEPort, "ACME challenge"}, {p.RedisPort, "access-queue store"}} {
		if r.port > 0 && port == r.port {
			return fmt.Sprintf("%s port %d is used internally by Corvus (%s)", strings.Trim(addr, "[]"), port, r.what)
		}
	}
	return ""
}

// StreamTarget is InternalTarget for streams, which also may not forward to the admin
// console on loopback or on this container (self: the forward host refers to this
// container): a stream passes the client's bytes unchanged, and the console trusts
// requests from local addresses that carry the gateway key.
func (p Paths) StreamTarget(addr string, port int, self bool) string {
	if why := p.InternalTarget(addr, port); why != "" {
		return why
	}
	if p.AdminPort > 0 && port == p.AdminPort && (isLoopback(addr) || self) {
		return fmt.Sprintf("%s port %d is used internally by Corvus (admin console)", strings.Trim(addr, "[]"), port)
	}
	return ""
}

// SelfHost reports whether a forward host refers to this container: its hostname, one of
// its interface addresses, or a name (such as the container name) that resolves to one.
func SelfHost(host string) bool {
	h := strings.Trim(strings.ToLower(host), "[]")
	if h == "" {
		return false
	}
	if name, err := os.Hostname(); err == nil && strings.EqualFold(name, h) {
		return true
	}
	own := map[string]bool{}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				own[n.IP.String()] = true
			}
		}
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || own[ip.String()]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, h)
	if err != nil {
		return false
	}
	for _, ip := range ips {
		if ip.IP.IsLoopback() || own[ip.IP.String()] {
			return true
		}
	}
	return false
}

// isLoopback reports whether a forward host means "this machine".
func isLoopback(host string) bool {
	h := strings.Trim(strings.ToLower(host), "[]")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	// 0.0.0.0 / :: (and 0.0.0.0/8) connect to the local machine as well
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 0 {
		return true
	}
	return ip.IsLoopback() || ip.IsUnspecified()
}

// HostGateway returns the address of the Docker host as seen from this container, or ""
// when the container shares the host's network (network_mode: host), where 127.0.0.1
// already is the host. It prefers host.docker.internal from hostsFile (extra_hosts:
// host-gateway) and otherwise uses the default route's gateway, which on a Docker bridge
// network is the host's address on that bridge.
func HostGateway(hostsFile, netDev, route string) string {
	if b, err := os.ReadFile(netDev); err == nil && strings.Contains(string(b), "docker0:") {
		return "" // the host's own interfaces are visible: host networking
	}
	if ip, ok := StaticHosts(hostsFile)["host.docker.internal"]; ok {
		return ip
	}
	f, err := os.Open(route)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// Iface Destination Gateway ... (hex, little-endian)
		fs := strings.Fields(sc.Text())
		if len(fs) < 3 || fs[1] != "00000000" || len(fs[2]) != 8 {
			continue
		}
		b, err := hex.DecodeString(fs[2])
		if err != nil {
			continue
		}
		if gw := net.IPv4(b[3], b[2], b[1], b[0]); !gw.IsUnspecified() {
			return gw.String()
		}
	}
	return ""
}

// IsLoopback reports whether a forward host (name or address) is this machine's loopback.
func IsLoopback(host string) bool { return isLoopback(host) }
