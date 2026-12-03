package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCmd(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestKeygenSignVerify(t *testing.T) {
	dir := t.TempDir()
	keys := filepath.Join(dir, "keys")
	code, out, _ := runCmd("keygen", keys)
	if code != 0 || !strings.HasPrefix(out, "public key: ") {
		t.Fatalf("keygen: code=%d out=%q", code, out)
	}
	pub := strings.TrimSpace(strings.TrimPrefix(out, "public key: "))
	keyFile := filepath.Join(keys, "bundle-signing.key")

	// the private key is readable by its owner only; the .pub file holds the printed key
	st, err := os.Stat(keyFile)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("private key mode = %v, %v", st.Mode().Perm(), err)
	}
	pubFile, _ := os.ReadFile(filepath.Join(keys, "bundle-signing.pub"))
	if strings.TrimSpace(string(pubFile)) != pub {
		t.Fatalf("pub file = %q, printed %q", pubFile, pub)
	}

	// an existing key is never overwritten
	before, _ := os.ReadFile(keyFile)
	if code, _, errOut := runCmd("keygen", keys); code != 1 || !strings.Contains(errOut, "refusing to overwrite") {
		t.Fatalf("second keygen: code=%d err=%q", code, errOut)
	}
	if after, _ := os.ReadFile(keyFile); !bytes.Equal(before, after) {
		t.Fatal("the existing private key was changed")
	}

	bundle := filepath.Join(dir, "bundle.json")
	data := []byte(`{"version":7,"signatures":[]}`)
	if err := os.WriteFile(bundle, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCmd("sign", bundle, keyFile); code != 0 || !strings.Contains(out, "signed") {
		t.Fatalf("sign: code=%d out=%q err=%q", code, out, errOut)
	}

	// the signature is a base64 Ed25519 signature over the exact bundle bytes — what
	// corvus-control checks (control/internal/sigs.Verify) with the compiled-in key
	sigB64, _ := os.ReadFile(bundle + ".sig")
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		t.Fatalf("signature file: %v (%d bytes)", err, len(sig))
	}
	pubKey, _ := base64.StdEncoding.DecodeString(pub)
	if !ed25519.Verify(pubKey, data, sig) {
		t.Fatal("signature does not verify with the generated public key")
	}

	if code, out, _ := runCmd("verify", bundle, pub); code != 0 || !strings.Contains(out, "signature OK") {
		t.Fatalf("verify: code=%d out=%q", code, out)
	}

	// a changed bundle, a changed signature and another key are all refused
	if err := os.WriteFile(bundle, append(data, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCmd("verify", bundle, pub); code != 1 || !strings.Contains(errOut, "signature INVALID") {
		t.Fatalf("verify of a changed bundle: code=%d err=%q", code, errOut)
	}
	if err := os.WriteFile(bundle, data, 0o644); err != nil {
		t.Fatal(err)
	}
	other, _, _ := ed25519.GenerateKey(nil)
	if code, _, errOut := runCmd("verify", bundle, base64.StdEncoding.EncodeToString(other)); code != 1 || !strings.Contains(errOut, "signature INVALID") {
		t.Fatalf("verify with another key: code=%d err=%q", code, errOut)
	}
	if code, _, _ := runCmd("verify", bundle, "AAAA"); code != 1 {
		t.Fatalf("verify with a short key: code=%d", code)
	}
	sig[0] ^= 1
	if err := os.WriteFile(bundle+".sig", []byte(base64.StdEncoding.EncodeToString(sig)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCmd("verify", bundle, pub); code != 1 {
		t.Fatalf("verify of a changed signature: code=%d", code)
	}
}

func TestBadInput(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "bundle.json")
	badKey := filepath.Join(dir, "bad.key")
	shortKey := filepath.Join(dir, "short.key")
	for path, content := range map[string]string{bundle: "{}", badKey: "not base64!", shortKey: "AAAA"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	missing := filepath.Join(dir, "missing")
	for _, c := range []struct {
		name string
		args []string
		code int
		want string // part of stderr
	}{
		{"no arguments", nil, 2, "usage:"},
		{"one argument", []string{"sign"}, 2, "usage:"},
		{"unknown command", []string{"publish", "x"}, 1, "unknown command publish"},
		{"sign without key", []string{"sign", bundle}, 1, "usage: sign"},
		{"verify without key", []string{"verify", bundle}, 1, "usage: verify"},
		{"sign missing bundle", []string{"sign", missing, badKey}, 1, "missing"},
		{"sign missing key", []string{"sign", bundle, missing}, 1, "missing"},
		{"sign undecodable key", []string{"sign", bundle, badKey}, 1, "illegal base64"},
		{"sign short key", []string{"sign", bundle, shortKey}, 1, "invalid private key"},
		{"verify missing bundle", []string{"verify", missing, "AAAA"}, 1, "missing"},
		{"verify unsigned bundle", []string{"verify", bundle, "AAAA"}, 1, "bundle.json.sig"},
		{"keygen under a file", []string{"keygen", filepath.Join(bundle, "keys")}, 1, "not a directory"},
	} {
		code, _, errOut := runCmd(c.args...)
		if code != c.code || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: code=%d stderr=%q, want code %d and %q", c.name, code, errOut, c.code, c.want)
		}
	}
	if _, err := os.Stat(bundle + ".sig"); err == nil {
		t.Error("a failed sign left a signature file")
	}

	// undecodable signature and public key
	if err := os.WriteFile(bundle+".sig", []byte("%%%"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCmd("verify", bundle, "AAAA"); code != 1 || !strings.Contains(errOut, "illegal base64") {
		t.Errorf("undecodable signature: code=%d stderr=%q", code, errOut)
	}
	if err := os.WriteFile(bundle+".sig", []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCmd("verify", bundle, "%%%"); code != 1 || !strings.Contains(errOut, "illegal base64") {
		t.Errorf("undecodable public key: code=%d stderr=%q", code, errOut)
	}
}
