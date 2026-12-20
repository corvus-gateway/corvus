package acme

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
)

// testGoogleKey returns a service account key JSON with a fresh RSA key.
func testGoogleKey(t *testing.T, project string) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	key := map[string]string{
		"type": "service_account", "project_id": project, "private_key_id": "0f1e2d3c4b5a69788796a5b4c3d2e1f0",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "acme-dns@" + project + ".iam.gserviceaccount.com", "client_id": "112233445566778899",
		"token_uri": "https://oauth2.googleapis.com/token",
	}
	if project == "" {
		delete(key, "project_id")
		key["client_email"] = "acme-dns@x.iam.gserviceaccount.com"
	}
	b, _ := json.MarshalIndent(key, "", "  ")
	return string(b)
}

// Errors are redacted with the key JSON and its parts, which can be quoted on their own.
func TestRedactGoogleKey(t *testing.T) {
	sa := testGoogleKey(t, "my-dns-project")
	var key map[string]string
	_ = json.Unmarshal([]byte(sa), &key)
	pemLines := strings.Split(key["private_key"], "\n")
	cred := Credentials{Values: map[string]string{"dns_google_credentials": sa, "dns_google_project": "my-dns-project"}}
	escaped, _ := json.Marshal(key["private_key"])
	msg := "googlecloud: oauth2: cannot fetch token: key " + string(escaped) + " line " + pemLines[3] + " for " + key["client_email"] +
		" id " + key["private_key_id"] + " in project my-dns-project; whole: " + sa
	got := redactError(msg, cred)
	for _, leak := range []string{pemLines[3], key["client_email"], key["private_key_id"], "BEGIN PRIVATE KEY", "MII"} {
		if strings.Contains(got, leak) {
			t.Fatalf("%q leaked in %q", leak, got)
		}
	}
	if !strings.Contains(got, "my-dns-project") {
		t.Fatalf("project redacted: %q", got)
	}
}
