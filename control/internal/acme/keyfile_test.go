package acme

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"corvus/control/internal/store"
)

var (
	testKeyOnce sync.Once
	testKey     *rsa.PrivateKey
)

// testKeyPEM returns an RSA key (made once per run) as PKCS #8 or PKCS #1 PEM.
func testKeyPEM(t *testing.T, pkcs1 bool) string {
	t.Helper()
	testKeyOnce.Do(func() {
		var err error
		if testKey, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			panic(err)
		}
	})
	if pkcs1 {
		return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(testKey)}))
	}
	der, err := x509.MarshalPKCS8PrivateKey(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

// testKeyFile writes the PKCS #8 test key to dir and returns its path.
func testKeyFile(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "transip.key")
	if err := os.WriteFile(p, []byte(testKeyPEM(t, false)), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// keyBody is a piece of the key's base64 body that must never appear in an error.
func keyBody(t *testing.T) string {
	lines := strings.Split(testKeyPEM(t, false), "\n")
	return lines[2]
}

func secretsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CORVUS_SECRETS_DIR", dir)
	return dir
}

// The key can be pasted as it comes (several lines), on one line, or as PKCS #1; it is
// stored as PKCS #8 PEM, the form lego's TransIP client reads.
func TestTransIPKeyText(t *testing.T) {
	want := testKeyPEM(t, false)
	oneLine := strings.Join(strings.Fields(want), " ")
	for name, key := range map[string]string{
		"multi-line": want,
		"one line":   oneLine,
		"quoted":     `"` + strings.TrimSpace(want) + `"`,
		"CRLF":       strings.ReplaceAll(want, "\n", "\r\n"),
		"PKCS #1":    testKeyPEM(t, true),
		"next line":  "\n" + want,
		"blank line": " \n\n" + want,
	} {
		text := "# TransIP\ndns_transip_username = acct\ndns_transip_key = " + key + "\nunrelated = x"
		c, err := ParseCredentials("transip", text)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.Values["dns_transip_key"] != want || c.Values["dns_transip_username"] != "acct" || len(c.Values) != 2 {
			t.Fatalf("%s: stored %+v", name, c.Values)
		}
	}
	// the key may come before the account name
	if _, err := ParseCredentials("transip", "dns_transip_key="+want+"dns_transip_username=acct"); err != nil {
		t.Fatal(err)
	}
	// an empty value followed by something other than a key stays empty
	if _, err := ParseCredentials("transip", "dns_transip_key =\ndns_transip_username = acct"); err == nil || !strings.Contains(err.Error(), "TransIP needs") {
		t.Fatalf("empty key: %v", err)
	}
	if _, err := ParseCredentials("transip", "dns_transip_username = acct\ndns_transip_key =\nMIIEv..."); err == nil || !strings.Contains(err.Error(), "key = value") {
		t.Fatalf("key body without BEGIN line: %v", err)
	}
}

func TestTransIPKeyRefused(t *testing.T) {
	secretsDir(t)
	key := testKeyPEM(t, false)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecDER, _ := x509.MarshalPKCS8PrivateKey(ec)
	ecPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ecDER}))
	lines := strings.Split(strings.TrimSpace(key), "\n")
	p, _ := ProviderByID("transip")
	for name, tc := range map[string]struct{ text, want string }{
		"template":     {p.Template, "replace the example value of dns_transip_key"},
		"no key":       {"dns_transip_username = acct", "TransIP needs dns_transip_username + dns_transip_key"},
		"no account":   {"dns_transip_key = " + key, "TransIP needs"},
		"not PEM":      {"dns_transip_username = acct\ndns_transip_key = secret-token", "dns_transip_key: not a private key in PEM format"},
		"truncated":    {"dns_transip_username = acct\ndns_transip_key = " + strings.Join(lines[:len(lines)-3], "\n") + "\n" + lines[len(lines)-1], "not a private key"},
		"no END line":  {"dns_transip_username = acct\ndns_transip_key = " + strings.Join(lines[:len(lines)-1], "\n"), "not a private key"},
		"broken body":  {"dns_transip_username = acct\ndns_transip_key = " + strings.Replace(key, lines[3], "!!!!", 1), "not a private key"},
		"certificate":  {"dns_transip_username = acct\ndns_transip_key = " + strings.ReplaceAll(key, "PRIVATE KEY", "CERTIFICATE"), "not a private key"},
		"EC key":       {"dns_transip_username = acct\ndns_transip_key = " + ecPEM, "not an RSA private key"},
		"outside file": {"dns_transip_username = acct\ndns_transip_key_file = /etc/letsencrypt/transip-rsa.key", "dns_transip_key_file: secret files must be inside"},
		"relative ref": {"dns_transip_username = acct\ndns_transip_key = file:transip.key", "full path"},
	} {
		_, err := ParseCredentials("transip", tc.text)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v, want %q", name, err, tc.want)
		}
		if strings.Contains(err.Error(), keyBody(t)) || strings.Contains(err.Error(), "secret-token") {
			t.Fatalf("%s: error quotes the key: %v", name, err)
		}
	}
}

// A key file in the secrets directory is kept as a reference and passed to lego by its
// real path; certbot-dns-transip's dns_transip_key_file (a plain path) is taken as one.
func TestTransIPKeyFromFile(t *testing.T) {
	dir := secretsDir(t)
	file := testKeyFile(t, dir)
	link := filepath.Join(dir, "link.key")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(file)
	for text, stored := range map[string]string{
		"dns_transip_username = acct\ndns_transip_key = file:" + link:      "file:" + link,
		"dns_transip_username = acct\ndns_transip_key_file = " + link:      "file:" + link,
		"dns_transip_username = acct\ndns_transip_key_file = file:" + link: "file:" + link,
	} {
		c, err := ParseCredentials("transip", text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		k := "dns_transip_key"
		if c.Values[k] == "" {
			k = "dns_transip_key_file"
		}
		if c.Values[k] != stored {
			t.Fatalf("%q: stored %+v", text, c.Values)
		}
		path, remove, err := keyFile(c.Values[k], "")
		if err != nil || path != real {
			t.Fatalf("%q: key file %q %v, want %q", text, path, err, real)
		}
		remove()
		if _, err := os.Stat(file); err != nil {
			t.Fatal("the administrator's key file was removed")
		}
		if _, err := dnsProvider("transip", c, ""); err != nil {
			t.Fatal(err)
		}
	}

	// lego reads the file as it is, so a PKCS #1 file is refused with a hint
	pkcs1 := filepath.Join(dir, "rsa.key")
	if err := os.WriteFile(pkcs1, []byte(testKeyPEM(t, true)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := ParseCredentials("transip", "dns_transip_username = acct\ndns_transip_key = file:"+pkcs1)
	if err == nil || !strings.Contains(err.Error(), "PKCS #1") || strings.Contains(err.Error(), keyBody(t)) {
		t.Fatalf("PKCS #1 file: %v", err)
	}
	// a file replaced by something that is not a key fails at the next order
	c, _ := ParseCredentials("transip", "dns_transip_username = acct\ndns_transip_key = file:"+file)
	if err := os.WriteFile(file, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := dnsProvider("transip", c, ""); err == nil || !strings.Contains(err.Error(), "not a private key") {
		t.Fatalf("replaced file: %v", err)
	}
}

// A key entered as text is written to a new owner-only file in the key directory for
// the time the provider is built, and removed right after.
func TestTransIPKeyTextFile(t *testing.T) {
	key := testKeyPEM(t, false)
	dir := filepath.Join(t.TempDir(), "acme-keys")
	path, remove, err := keyFile(key, dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("key written to %s", path)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode: %v %v", st, err)
	}
	if dst, _ := os.Stat(dir); dst.Mode().Perm() != 0o700 {
		t.Fatalf("key directory mode %v", dst.Mode())
	}
	if b, _ := os.ReadFile(path); string(b) != key {
		t.Fatal("key file content")
	}
	remove()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("key file not removed")
	}

	c, err := ParseCredentials("transip", "dns_transip_username = acct\ndns_transip_key = "+key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dnsProvider("transip", c, dir); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("key files left: %v", left)
	}
	// no directory configured: refused rather than written elsewhere
	if _, err := dnsProvider("transip", c, ""); err == nil || strings.Contains(err.Error(), keyBody(t)) {
		t.Fatalf("no key directory: %v", err)
	}
	// a broken stored key is refused before anything is written
	bad := Credentials{Values: map[string]string{"dns_transip_username": "acct", "dns_transip_key": strings.Replace(key, keyBody(t), "!!!!", 1)}}
	if _, err := dnsProvider("transip", bad, dir); err == nil || strings.Contains(err.Error(), keyBody(t)) {
		t.Fatalf("broken key: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("key files left: %v", left)
	}
}

func TestPrepareKeyDir(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "run", "acme-keys")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(dir, "key-1.pem")
	if err := os.WriteFile(leftover, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PrepareKeyDir(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatal("leftover key file kept")
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v", st.Mode())
	}
	_ = os.Chmod(dir, 0o755)
	if err := PrepareKeyDir(dir, false); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Fatalf("mode not restored: %v", st.Mode())
	}
	// a link put in place of the directory is refused
	link := filepath.Join(base, "link")
	if err := os.Symlink(base, link); err != nil {
		t.Fatal(err)
	}
	if err := PrepareKeyDir(link, false); err == nil {
		t.Fatal("symbolic link accepted")
	}
}

// At issuance a referenced key file is not read into the credentials (it is passed on
// by path); other references still are.
func TestTransIPRenewalCredentials(t *testing.T) {
	dir := secretsDir(t)
	file := testKeyFile(t, dir)
	s := testService(t)
	s.KeyDir = filepath.Join(t.TempDir(), "keys")
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(dir, "account"), []byte("acct\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"dns_transip_username = file:" + filepath.Join(dir, "account") + "\ndns_transip_key = file:" + file,
		"dns_transip_username = acct\ndns_transip_key = " + testKeyPEM(t, false),
	} {
		cred, err := ParseCredentials("transip", text)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := SaveCredential(ctx, s.Store, s.Key, "", "transip", cred)
		if err != nil {
			t.Fatal(err)
		}
		c := &store.Certificate{Name: "c", Kind: "acme", Domains: []string{"*.example.nl"}, NotAfter: time.Now().Add(time.Hour),
			ACME: store.ACMEInfo{Email: "a@example.nl", Challenge: "dns-01", DNSProvider: "transip"}, DNSCredentialID: &saved.ID}
		if err := s.Store.CreateCertificate(ctx, c); err != nil {
			t.Fatal(err)
		}
		p, got, err := s.dnsCredentials(ctx, c)
		if err != nil || p != "transip" || got.Values["dns_transip_username"] != "acct" || got.Values["dns_transip_key"] != cred.Values["dns_transip_key"] {
			t.Fatalf("%s %+v %v", p, got.Values, err)
		}
		if _, err := dnsProvider(p, got, s.KeyDir); err != nil {
			t.Fatal(err)
		}
	}
}
