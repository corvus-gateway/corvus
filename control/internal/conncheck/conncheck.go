// Package conncheck tries a forward target the way the gateway reaches it: the name is
// resolved through the gateway's DNS resolver as a fully-qualified name (nginx applies
// no resolv.conf search domains), then a TCP connection is opened and, for https, a TLS
// handshake is made with the forward host as SNI. The certificate is verified when the
// host verifies it (Checker.Verify, mirroring the rendered proxy_ssl_verify), and not
// otherwise, exactly as the gateway will treat the backend.
package conncheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Failure kinds.
const (
	KindDNS         = "dns"         // the name does not resolve (or the resolver does not answer)
	KindRefused     = "refused"     // nothing listens on the port (or a firewall rejects)
	KindTimeout     = "timeout"     // no answer: firewall dropping, wrong address, service down
	KindUnreachable = "unreachable" // no route to the address (wrong network, overlapping subnet)
	KindTLS         = "tls"         // TCP works, the TLS handshake does not (plain HTTP port?)
	KindCertificate = "certificate" // TLS works, but the certificate is not trusted or has another name
	KindOther       = "other"
)

// DefaultTimeout bounds a whole check (DNS + connect + TLS).
const DefaultTimeout = 5 * time.Second

// Result of a check.
type Result struct {
	OK        bool     `json:"ok"`
	Kind      string   `json:"kind,omitempty"`      // failure kind (see the Kind constants)
	Message   string   `json:"message,omitempty"`   // the underlying error
	Target    string   `json:"target"`              // forward host as the gateway uses it (after mapping)
	Address   string   `json:"address,omitempty"`   // address connected to (or the first one that failed)
	Addresses []string `json:"addresses,omitempty"` // all addresses tried, when the name has several
	TimeMS    int64    `json:"time_ms"`
	// Refused: why the check was not made (Checker.Refuse); not sent to the console.
	Refused string `json:"-"`
}

// MaxAddresses bounds how many resolved addresses of a name are tried.
const MaxAddresses = 8

// Checker checks forward targets. The zero value resolves with the system resolver;
// set Resolver to the gateway's.
type Checker struct {
	Resolver string // nginx "resolver" value, e.g. "127.0.0.11" or "[fd00::1]:53 1.1.1.1"
	IPv6     bool   // the resolver may return IPv6 addresses (resolver ... ipv6=on)
	Timeout  time.Duration

	// Refuse (optional) says why a resolved address may not be tried ("" = allowed): a
	// name that resolves to one of Corvus's own loopback services is not probed either.
	Refuse func(ip string, port int) string

	// Verify (optional) makes an https check verify the backend's certificate the way
	// a host with certificate verification does; nil = no verification (a host that
	// has it turned off).
	Verify *Verify

	// Lookup and Dial replace DNS and TCP (tests); nil = real ones.
	Lookup func(ctx context.Context, network, host string) ([]net.IP, error)
	Dial   func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Verify is how a backend certificate is checked: the name it must be issued for
// ("" = the forward host) and the CAs it must chain to (nil = the system's).
type Verify struct {
	Name  string
	Roots *x509.CertPool
}

// ResolverAddr turns an nginx resolver value into a host:port for DNS queries: the first
// address, port 53 unless given. "" when there is none.
func ResolverAddr(v string) string {
	for _, f := range strings.Fields(v) {
		if strings.Contains(f, "=") { // valid=30s, ipv6=off, ...
			continue
		}
		if ip := net.ParseIP(strings.Trim(f, "[]")); ip != nil {
			return net.JoinHostPort(ip.String(), "53")
		}
		if h, p, err := net.SplitHostPort(f); err == nil {
			return net.JoinHostPort(strings.Trim(h, "[]"), p)
		}
		return net.JoinHostPort(f, "53")
	}
	return ""
}

func (c *Checker) lookup(ctx context.Context, host string) ([]net.IP, error) {
	network := "ip4"
	if c.IPv6 {
		network = "ip"
	}
	// A trailing dot makes the name fully qualified: no search domains, like nginx.
	fqdn := strings.TrimSuffix(host, ".") + "."
	if c.Lookup != nil {
		return c.Lookup(ctx, network, fqdn)
	}
	r := &net.Resolver{PreferGo: true, StrictErrors: true}
	if addr := ResolverAddr(c.Resolver); addr != "" {
		r.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
	}
	return r.LookupIP(ctx, network, fqdn)
}

func (c *Checker) dial(ctx context.Context, addr string) (net.Conn, error) {
	if c.Dial != nil {
		return c.Dial(ctx, "tcp", addr)
	}
	var d net.Dialer
	return d.DialContext(ctx, "tcp", addr)
}

// Check tries scheme://host:port. host is the forward host as the gateway uses it
// (compiler mapping applied: an IP address, possibly bracketed, or a DNS name).
func (c *Checker) Check(ctx context.Context, scheme, host string, port int) Result {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	name := strings.Trim(host, "[]")
	res := Result{Target: name}
	done := func(kind string, err error) Result {
		res.TimeMS = time.Since(start).Milliseconds()
		if err != nil {
			res.Kind, res.Message = kind, err.Error()
		} else {
			res.OK = true
		}
		return res
	}

	var ips []net.IP
	if ip := net.ParseIP(name); ip != nil {
		ips = []net.IP{ip}
	} else {
		var err error
		if ips, err = c.lookup(ctx, name); err != nil {
			return done(KindDNS, dnsError(name, err))
		}
		if len(ips) == 0 {
			return done(KindDNS, errors.New(name+": no address"))
		}
		// nginx resolves the name when it loads the configuration and round-robins
		// over all its addresses: each of them has to work
		if len(ips) > MaxAddresses {
			ips = ips[:MaxAddresses]
		}
		if c.Refuse != nil {
			for _, ip := range ips {
				if why := c.Refuse(ip.String(), port); why != "" {
					res.Refused = why
					return done(KindOther, errors.New(why))
				}
			}
		}
	}
	addrs := make([]string, len(ips))
	for i, ip := range ips {
		addrs[i] = net.JoinHostPort(ip.String(), strconv.Itoa(port))
	}
	if len(addrs) > 1 {
		res.Addresses = addrs
	}
	// all addresses at once, within the same deadline
	type outcome struct {
		kind string
		err  error
	}
	outs := make([]outcome, len(addrs))
	var wg sync.WaitGroup
	for i, a := range addrs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k, err := c.try(ctx, scheme, name, a)
			outs[i] = outcome{k, err}
		}()
	}
	wg.Wait()
	var failed []string
	for i, o := range outs {
		if o.err == nil {
			continue
		}
		if len(failed) == 0 {
			res.Address, res.Kind = addrs[i], o.kind
		}
		if len(addrs) > 1 {
			failed = append(failed, addrs[i]+": "+o.err.Error())
		} else {
			failed = append(failed, o.err.Error())
		}
	}
	if len(failed) > 0 {
		msg := strings.Join(failed, "; ")
		if len(addrs) > 1 {
			msg = fmt.Sprintf("%d of %d addresses failed: %s", len(failed), len(addrs), msg)
		}
		return done(res.Kind, errors.New(msg))
	}
	res.Address = addrs[0]
	return done("", nil)
}

// try connects to one address and, for https, makes the TLS handshake.
func (c *Checker) try(ctx context.Context, scheme, name, addr string) (string, error) {
	conn, err := c.dial(ctx, addr)
	if err != nil {
		return dialKind(ctx, err), err
	}
	defer conn.Close()
	if scheme == "https" {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12}
		if v := c.Verify; v != nil {
			// like the gateway with proxy_ssl_verify on: chain and name must be right
			cfg.RootCAs, cfg.ServerName = v.Roots, name
			if v.Name != "" {
				cfg.ServerName = v.Name
			}
		} else {
			// the host has verification turned off, and so has the gateway for it
			cfg.InsecureSkipVerify = true // #nosec G402 -- explicit per-host setting, mirrored here
			if net.ParseIP(name) == nil {
				cfg.ServerName = name // SNI: the forward host (an IP address sends none)
			}
		}
		tc := tls.Client(conn, cfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			var ce *tls.CertificateVerificationError
			if errors.As(err, &ce) {
				return KindCertificate, err
			}
			if ctx.Err() != nil {
				// the port accepts connections but does not answer a TLS client hello
				return KindTLS, errors.New("TCP connected, but no TLS response")
			}
			return KindTLS, err
		}
	}
	return "", nil
}

// dnsError shortens a resolver error to what matters.
func dnsError(name string, err error) error {
	var de *net.DNSError
	if errors.As(err, &de) {
		switch {
		case de.IsNotFound:
			return errors.New(name + ": no such name (NXDOMAIN or no address)")
		case de.IsTimeout:
			return errors.New(name + ": the DNS resolver did not answer")
		}
	}
	return err
}

// dialKind classifies a connection error.
func dialKind(ctx context.Context, err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return KindRefused
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return KindUnreachable
	case ctx.Err() != nil, errors.Is(err, os.ErrDeadlineExceeded), errors.Is(err, context.DeadlineExceeded),
		errors.As(err, &ne) && ne.Timeout():
		return KindTimeout
	}
	return KindOther
}

// Target is a forward target to check: Host as the gateway uses it (see Check).
type Target struct {
	Host string
	Port int
}

// MaxParallel bounds how many targets of one CheckAll are checked at once.
const MaxParallel = 8

// CheckAll checks several targets (a proxy host's backends) with the same scheme, at
// most MaxParallel at a time; the results are in the order of targets.
func (c *Checker) CheckAll(ctx context.Context, scheme string, targets []Target) []Result {
	out := make([]Result, len(targets))
	sem := make(chan struct{}, MaxParallel)
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[i] = c.Check(ctx, scheme, t.Host, t.Port)
		}()
	}
	wg.Wait()
	return out
}
