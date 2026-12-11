package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"log/slog"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAdminHosts(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want []string
		warn string
	}{
		{name: "empty uses the defaults", raw: "", want: []string{"localhost", "127.0.0.1"}},
		{name: "splits and trims", raw: " corvus.example.com , 10.0.0.5 ", want: []string{"localhost", "127.0.0.1", "corvus.example.com", "10.0.0.5"}},
		{name: "lower-cases", raw: "CORVUS.EXAMPLE.COM", want: []string{"localhost", "127.0.0.1", "corvus.example.com"}},
		{name: "bracketed IPv6", raw: "[2001:db8::1]", want: []string{"localhost", "127.0.0.1", "2001:db8::1"}},
		{name: "wildcard domain", raw: "*.example.com", want: []string{"localhost", "127.0.0.1", "*.example.com"}},
		{name: "IPv6 without brackets", raw: "2001:db8::1", want: []string{"localhost", "127.0.0.1", "2001:db8::1"}},
		{name: "empty entries are skipped", raw: "a.example.com,, ,b.example.com,", want: []string{"localhost", "127.0.0.1", "a.example.com", "b.example.com"}},
		{name: "scheme is dropped", raw: "https://corvus.example.com", want: []string{"localhost", "127.0.0.1"}, warn: "without http:// or https://"},
		{name: "port is dropped", raw: "corvus.example.com:9443", want: []string{"localhost", "127.0.0.1"}, warn: "without a port"},
		{name: "IP with port is dropped", raw: "203.0.113.10:9443", want: []string{"localhost", "127.0.0.1"}, warn: "without a port"},
		{name: "path is dropped", raw: "corvus.example.com/", want: []string{"localhost", "127.0.0.1"}, warn: "without a path"},
		{name: "non-ASCII name is dropped", raw: "tëst.example", want: []string{"localhost", "127.0.0.1"}, warn: "use a host name or IP address"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			log := slog.New(slog.NewTextHandler(&out, nil))
			got := adminHosts(tc.raw, log)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("adminHosts(%q) = %v, want %v", tc.raw, got, tc.want)
			}
			if tc.warn != "" && !strings.Contains(out.String(), tc.warn) {
				t.Errorf("warning %q does not contain %q", out.String(), tc.warn)
			}
			if tc.warn == "" && out.Len() != 0 {
				t.Errorf("unexpected warning: %q", out.String())
			}
		})
	}
}

// The issue asks us to confirm that a non-ASCII name fails x509 creation.
func TestNonASCIIHostFailsX509(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"},
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"tëst.example"},
	}
	_, err = x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err == nil {
		t.Fatal("expected x509.CreateCertificate to reject a non-ASCII DNS name")
	}
}
