// corvus-bundle signs managed rule bundles (body signatures + virtual-patch templates).
//
//	corvus-bundle keygen <dir>              writes bundle-signing.key (private, keep offline) and .pub
//	corvus-bundle sign <bundle.json> <key>  writes <bundle.json>.sig (base64 Ed25519 signature)
//	corvus-bundle verify <bundle.json> <pub-base64>
//
// The public key is compiled into corvus-control (control/internal/sigs/key.go).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the process exit code (0 ok, 1 failure, 2 usage).
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "usage: corvus-bundle keygen <dir> | sign <bundle.json> <key> | verify <bundle.json> <pub>")
		return 2
	}
	var err error
	switch args[0] {
	case "keygen":
		err = keygen(args[1], stdout)
	case "sign":
		if len(args) != 3 {
			err = errors.New("usage: sign <bundle.json> <key>")
			break
		}
		err = sign(args[1], args[2], stdout)
	case "verify":
		if len(args) != 3 {
			err = errors.New("usage: verify <bundle.json> <pub-base64>")
			break
		}
		err = verify(args[1], args[2], stdout)
	default:
		err = errors.New("unknown command " + args[0])
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func keygen(dir string, stdout io.Writer) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	keyPath := filepath.Join(dir, "bundle-signing.key")
	if _, err := os.Stat(keyPath); err == nil {
		return errors.New("refusing to overwrite " + keyPath)
	}
	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(priv.Seed())+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "bundle-signing.pub"), []byte(base64.StdEncoding.EncodeToString(pub)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "public key:", base64.StdEncoding.EncodeToString(pub))
	return nil
}

func sign(bundle, keyFile string, stdout io.Writer) error {
	data, err := os.ReadFile(bundle)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return err
	}
	if len(seed) != ed25519.SeedSize {
		return errors.New("invalid private key")
	}
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), data)
	if err := os.WriteFile(bundle+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "signed", bundle)
	return nil
}

func verify(bundle, pubB64 string, stdout io.Writer) error {
	data, err := os.ReadFile(bundle)
	if err != nil {
		return err
	}
	sigRaw, err := os.ReadFile(bundle + ".sig")
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigRaw)))
	if err != nil {
		return err
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pubB64))
	if err != nil {
		return err
	}
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, data, sig) {
		return errors.New("signature INVALID")
	}
	fmt.Fprintln(stdout, "signature OK")
	return nil
}
