package acme

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/seal"
	"corvus/control/internal/store"
)

func testService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "corvus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &Service{Store: st, Key: key}
}

// legacyCert creates a DNS-01 certificate the way older versions stored it: with its own sealed secret.
func legacyCert(t *testing.T, s *Service, provider string, cred Credentials) int64 {
	t.Helper()
	raw, _ := json.Marshal(cred)
	sealed, err := seal.Seal(s.Key, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := &store.Certificate{Name: "c", Kind: "acme", Domains: []string{"*.example.com"}, NotAfter: time.Now().Add(time.Hour), AutoRenew: true,
		ACME: store.ACMEInfo{Email: "a@example.com", Challenge: "dns-01", DNSProvider: provider, Credentials: sealed}}
	if err := s.Store.CreateCertificate(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

func TestAutoName(t *testing.T) {
	list := []store.DNSCredential{{Name: "Cloudflare"}, {Name: "Cloudflare 2"}, {Name: "DigitalOcean"}}
	if got := AutoName(list, "cloudflare"); got != "Cloudflare 3" {
		t.Fatalf("got %q", got)
	}
	if got := AutoName(list, "duckdns"); got != "DuckDNS" {
		t.Fatalf("got %q", got)
	}
}

// Older certificates keep renewing from their own secret, and the startup move turns
// them into saved credentials: one per distinct provider+secret.
func TestAdoptLegacyCredentials(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	a := legacyCert(t, s, "cloudflare", Credentials{APIToken: "tok-a"})
	b := legacyCert(t, s, "cloudflare", Credentials{APIToken: "tok-a"})
	c := legacyCert(t, s, "cloudflare", Credentials{APIToken: "tok-c"})
	d := legacyCert(t, s, "duckdns", Credentials{Values: map[string]string{"dns_duckdns_token": "duck"}})

	cert, _ := s.Store.CertificateByID(ctx, a)
	if p, cred, err := s.dnsCredentials(ctx, cert); err != nil || p != "cloudflare" || cred.APIToken != "tok-a" {
		t.Fatalf("legacy renewal credentials: %s %+v %v", p, cred, err)
	}

	n, err := s.AdoptLegacyCredentials(ctx)
	if err != nil || n != 4 {
		t.Fatalf("adopt: %d %v", n, err)
	}
	list, _ := s.Store.ListDNSCredentials(ctx)
	if len(list) != 3 {
		t.Fatalf("want 3 de-duplicated credentials, got %+v", list)
	}
	names := map[string]int{}
	for _, x := range list {
		names[x.Name] = x.UsedBy
	}
	if names["Cloudflare"] != 2 || names["Cloudflare 2"] != 1 || names["DuckDNS"] != 1 {
		t.Fatalf("names/usage: %v", names)
	}
	ca, _ := s.Store.CertificateByID(ctx, a)
	cb, _ := s.Store.CertificateByID(ctx, b)
	cc, _ := s.Store.CertificateByID(ctx, c)
	cd, _ := s.Store.CertificateByID(ctx, d)
	if ca.DNSCredentialID == nil || cb.DNSCredentialID == nil || *ca.DNSCredentialID != *cb.DNSCredentialID || *cc.DNSCredentialID == *ca.DNSCredentialID {
		t.Fatalf("references: %v %v %v", ca.DNSCredentialID, cb.DNSCredentialID, cc.DNSCredentialID)
	}
	if ca.ACME.Credentials != "" || ca.ACME.Email != "a@example.com" || ca.ACME.Challenge != "dns-01" {
		t.Fatalf("legacy secret not dropped / info lost: %+v", ca.ACME)
	}
	if p, cred, err := s.dnsCredentials(ctx, cd); err != nil || p != "duckdns" || cred.Values["dns_duckdns_token"] != "duck" {
		t.Fatalf("moved credentials: %s %+v %v", p, cred, err)
	}
	if n, err := s.AdoptLegacyCredentials(ctx); err != nil || n != 0 {
		t.Fatalf("second run: %d %v", n, err)
	}
}

// Renewals read the referenced credential, so replacing its secret applies to every
// certificate that uses it.
func TestRenewalUsesSavedCredential(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	saved, err := SaveCredential(ctx, s.Store, s.Key, "", "cloudflare", Credentials{APIToken: "old"})
	if err != nil || saved.Name != "Cloudflare" {
		t.Fatalf("save: %+v %v", saved, err)
	}
	var ids []int64
	for i := 0; i < 2; i++ {
		c := &store.Certificate{Name: "c", Kind: "acme", Domains: []string{"*.example.com"}, NotAfter: time.Now().Add(time.Hour),
			ACME: store.ACMEInfo{Email: "a@example.com", Challenge: "dns-01", DNSProvider: "cloudflare"}, DNSCredentialID: &saved.ID}
		if err := s.Store.CreateCertificate(ctx, c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	saved.Secret, _ = SealCredential(s.Key, Credentials{APIToken: "new"})
	if err := s.Store.UpdateDNSCredential(ctx, saved); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		c, _ := s.Store.CertificateByID(ctx, id)
		p, cred, err := s.dnsCredentials(ctx, c)
		if err != nil || p != "cloudflare" || cred.APIToken != "new" {
			t.Fatalf("certificate %d: %s %+v %v", id, p, cred, err)
		}
		if _, err := dnsProvider(p, cred, ""); err != nil {
			t.Fatal(err)
		}
	}
}

// Imported certificates share one saved credential per provider and secret.
func TestReuseOrSaveCredential(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	a, created, err := ReuseOrSaveCredential(ctx, s.Store, s.Key, "cloudflare", Credentials{APIToken: "t"})
	if err != nil || !created {
		t.Fatalf("first: %v %v", created, err)
	}
	b, created, err := ReuseOrSaveCredential(ctx, s.Store, s.Key, "cloudflare", Credentials{APIToken: "t"})
	if err != nil || created || b.ID != a.ID {
		t.Fatalf("same secret not reused: %+v %v %v", b, created, err)
	}
	c, created, err := ReuseOrSaveCredential(ctx, s.Store, s.Key, "cloudflare", Credentials{APIToken: "other"})
	if err != nil || !created || c.ID == a.ID || c.Name != "Cloudflare 2" {
		t.Fatalf("different secret: %+v %v %v", c, created, err)
	}
}

// A per-certificate secret that decrypts to something other than credentials is an
// error for the renewal, and is left in place by the move to saved credentials.
func TestLegacyCredentialsUnreadable(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	sealed, err := seal.Seal(s.Key, "not json")
	if err != nil {
		t.Fatal(err)
	}
	c := &store.Certificate{Name: "c", Kind: "acme", Domains: []string{"*.example.com"}, NotAfter: time.Now().Add(time.Hour),
		ACME: store.ACMEInfo{Email: "a@example.com", Challenge: "dns-01", DNSProvider: "cloudflare", Credentials: sealed}}
	if err := s.Store.CreateCertificate(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.dnsCredentials(ctx, c); err == nil {
		t.Fatal("unreadable secret accepted")
	}
	if n, err := s.AdoptLegacyCredentials(ctx); err != nil || n != 0 {
		t.Fatalf("adopt: %d %v", n, err)
	}
	if got, _ := s.Store.CertificateByID(ctx, c.ID); got.DNSCredentialID != nil || got.ACME.Credentials != sealed {
		t.Fatalf("certificate changed: %+v", got)
	}
}

// A credential value can name a secret file: the reference is stored, checked when
// it is entered and read for every order, so replacing the file rotates the secret.
func TestCredentialFileReference(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CORVUS_SECRETS_DIR", dir)
	file := filepath.Join(dir, "duckdns")
	if err := os.WriteFile(file, []byte("tok-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cred, err := ParseCredentials("duckdns", "dns_duckdns_token = file:"+file)
	if err != nil || cred.Values["dns_duckdns_token"] != "file:"+file {
		t.Fatalf("parse: %+v %v", cred, err)
	}
	for text, want := range map[string]string{
		"dns_duckdns_token = file:" + filepath.Join(dir, "missing"): "dns_duckdns_token: the file " + filepath.Join(dir, "missing") + " cannot be read",
		"dns_duckdns_token = file:/data/corvus.key":                 "secret files must be inside " + dir + " (CORVUS_SECRETS_DIR)",
		"dns_duckdns_token = " + PlaceholderToken:                   "replace the example value",
		"# dns_duckdns_token = file:" + file:                        "DuckDNS needs dns_duckdns_token",
	} {
		if _, err := ParseCredentials("duckdns", text); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%q: %v, want %q", text, err, want)
		}
	}

	s := testService(t)
	ctx := context.Background()
	saved, err := SaveCredential(ctx, s.Store, s.Key, "", "duckdns", cred)
	if err != nil {
		t.Fatal(err)
	}
	c := &store.Certificate{Name: "c", Kind: "acme", Domains: []string{"*.example.com"}, NotAfter: time.Now().Add(time.Hour),
		ACME: store.ACMEInfo{Email: "a@example.com", Challenge: "dns-01", DNSProvider: "duckdns"}, DNSCredentialID: &saved.ID}
	if err := s.Store.CreateCertificate(ctx, c); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tok-1", "tok-2"} {
		if err := os.WriteFile(file, []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
		p, got, err := s.dnsCredentials(ctx, c)
		if err != nil || got.Values["dns_duckdns_token"] != want {
			t.Fatalf("want %s: %+v %v", want, got, err)
		}
		if _, err := dnsProvider(p, got, ""); err != nil {
			t.Fatal(err)
		}
	}
	// the stored secret still holds the reference, not the file's content
	if open, _ := OpenCredential(s.Key, saved); open.Values["dns_duckdns_token"] != "file:"+file {
		t.Fatalf("stored: %+v", open)
	}
	// a file removed later fails the order with a message naming it
	_ = os.Remove(file)
	if _, _, err := s.dnsCredentials(ctx, c); err == nil || !strings.Contains(err.Error(), file+" cannot be read") {
		t.Fatalf("removed file: %v", err)
	}
	// older certificates with their own secret resolve references too (Cloudflare fields)
	if err := os.WriteFile(file, []byte("cf-1"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy, _ := s.Store.CertificateByID(ctx, legacyCert(t, s, "cloudflare", Credentials{APIToken: "file:" + file}))
	if _, got, err := s.dnsCredentials(ctx, legacy); err != nil || got.APIToken != "cf-1" {
		t.Fatalf("legacy: %+v %v", got, err)
	}
}

func TestChinaDNSCredentialFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CORVUS_SECRETS_DIR", dir)
	for _, tc := range []struct{ provider, key, prefix, secret string }{
		{"aliyun", "dns_aliyun_access_key_secret", "dns_aliyun_access_key=access-id\n", "ram-secret"},
		{"tencentcloud", "dns_tencentcloud_secret_key", "dns_tencentcloud_secret_id=secret-id\n", "cloud-secret"},
		{"dnspod", "dns_dnspod_api_token", "", "12345,dns-secret"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			f := filepath.Join(dir, tc.provider)
			if err := os.WriteFile(f, []byte(tc.secret+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			cred, err := ParseCredentials(tc.provider, tc.prefix+tc.key+"=file:"+f)
			if err != nil {
				t.Fatal(err)
			}
			if cred.Values[tc.key] != "file:"+f {
				t.Fatal("file reference replaced by secret")
			}
			resolved, err := cred.resolved(nil)
			if err != nil || resolved.Values[tc.key] != tc.secret {
				t.Fatalf("resolve credentials: %v", err)
			}
			if _, err := dnsProvider(tc.provider, resolved, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := ParseCredentials(tc.provider, tc.prefix); err == nil {
				t.Fatal("missing secret accepted")
			}
		})
	}
}
