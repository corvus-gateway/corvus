package validate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
)

func testCert(t *testing.T) (certPEM, keyPEM string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kder, _ := x509.MarshalECPrivateKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}))
}

// The certificate settings of a host's HTTPS backends: the expected name is a host name
// or an address, the CA bundle certificates only (never a key), normalized when stored.
func TestBackendTLS(t *testing.T) {
	cert, key := testCert(t)
	host := func(b store.BackendTLS) (*store.ProxyHost, error) {
		h := &store.ProxyHost{Domains: []string{"a.example.com"}, ForwardScheme: "https", ForwardHost: "app", ForwardPort: 443, BackendTLS: b}
		return h, ProxyHost(h)
	}
	h, err := host(store.BackendTLS{Verify: true, Name: "  App.Corp.Example ", CA: "\n" + cert + "\n" + cert + "  "})
	if err != nil {
		t.Fatal(err)
	}
	if h.BackendTLS.Name != "app.corp.example" || h.BackendTLS.CA != cert+cert {
		t.Fatalf("not normalized: %+v", h.BackendTLS)
	}
	for _, ok := range []store.BackendTLS{{}, {Verify: true}, {Verify: true, Name: "10.0.0.5"}, {Verify: false, CA: cert}} {
		if _, err := host(ok); err != nil {
			t.Errorf("%+v: %v", ok, err)
		}
	}
	for field, b := range map[string]store.BackendTLS{
		"backend_tls.name": {Verify: true, Name: "bad name;"},
		"backend_tls.ca":   {Verify: true, CA: "not pem"},
	} {
		_, err := host(b)
		errs, _ := err.(Errors)
		if len(errs) != 1 || errs[0].Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
	for name, ca := range map[string]string{
		"private key":       cert + key,
		"trailing garbage":  cert + "proxy_pass http://evil;",
		"broken":            "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n",
		"too large":         strings.Repeat(cert, MaxBackendCABytes/len(cert)+1),
		"directive in name": "-----BEGIN CERTIFICATE-----;\n}",
	} {
		if _, err := host(store.BackendTLS{Verify: true, CA: ca}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
