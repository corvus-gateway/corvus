package acme

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"corvus/control/internal/secretfile"
)

// Some lego providers read an API private key from a file (TransIP) instead of taking
// a token. Corvus keeps credentials as text, so such a key is entered either as a file
// reference (see secretfile), whose checked real path is passed on as it is, or as the
// PEM text, which is written to a private file just while the provider is built (the
// library reads the key then) and removed right after. Errors never quote the key.

// PlaceholderKey is the example key in a template; like PlaceholderToken it is
// rejected so a forgotten edit fails at save time.
const PlaceholderKey = "-----BEGIN PRIVATE KEY-----\n(paste the key here)\n-----END PRIVATE KEY-----"

var pemBlock = regexp.MustCompile(`(?s)-----BEGIN ([A-Z0-9 ]+)-----(.*?)-----END ([A-Z0-9 ]+)-----`)

var errNotKey = errors.New("not a private key in PEM format (-----BEGIN PRIVATE KEY----- … -----END PRIVATE KEY-----)")

var errNotRSA = errors.New("not an RSA private key")

// pkcs8Key returns the RSA private key in text as PKCS #8 PEM. The key may have lost
// its line breaks (pasted on one line) and may be PKCS #1 ("BEGIN RSA PRIVATE KEY").
func pkcs8Key(text string) (string, error) {
	m := pemBlock.FindStringSubmatch(text)
	if m == nil || m[1] != m[3] {
		return "", errNotKey
	}
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(m[2]), ""))
	if err != nil {
		return "", errNotKey
	}
	var key any
	switch m[1] {
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(der)
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(der)
	default:
		return "", errNotKey
	}
	if err != nil {
		return "", errNotKey
	}
	if _, ok := key.(*rsa.PrivateKey); !ok {
		return "", errNotRSA
	}
	if der, err = x509.MarshalPKCS8PrivateKey(key); err != nil {
		return "", errNotKey
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), nil
}

// checkKeyFile checks that a key file's content is what lego's TransIP client reads:
// an RSA key in PKCS #8 PEM. A file is passed on unchanged, so it is not converted.
func checkKeyFile(content string) error {
	block, _ := pem.Decode([]byte(content))
	if block == nil {
		return errNotKey
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		if block.Type == "RSA PRIVATE KEY" {
			return errors.New("a PKCS #1 key (BEGIN RSA PRIVATE KEY); convert it with: openssl pkcs8 -topk8 -nocrypt -in old.key -out new.key")
		}
		return errNotKey
	}
	if _, ok := key.(*rsa.PrivateKey); !ok {
		return errNotRSA
	}
	return nil
}

// parseKey checks a key value at save time and returns the value to store: a file
// reference (a "_file" key's plain path, as certbot plugins take it, becomes one) or
// the key as PKCS #8 PEM.
func parseKey(k, v string) (string, error) {
	if strings.HasSuffix(k, "_file") && !secretfile.IsRef(v) {
		v = secretfile.Prefix + v
	}
	if secretfile.IsRef(v) {
		_, content, err := secretfile.ResolveFile(v)
		if err != nil {
			return "", err
		}
		if err := checkKeyFile(content); err != nil {
			return "", fmt.Errorf("the file is %w", err)
		}
		return v, nil
	}
	return pkcs8Key(v)
}

// keyFile returns the path of a file holding the key value v (see parseKey) and a
// function that removes the file again when Corvus wrote it to dir.
func keyFile(v, dir string) (string, func(), error) {
	if secretfile.IsRef(v) {
		path, content, err := secretfile.ResolveFile(v)
		if err != nil {
			return "", nil, err
		}
		if err := checkKeyFile(content); err != nil {
			return "", nil, fmt.Errorf("the file is %w", err)
		}
		return path, func() {}, nil
	}
	key, err := pkcs8Key(v)
	if err != nil {
		return "", nil, err
	}
	if dir == "" {
		return "", nil, errors.New("no private directory for key files")
	}
	if err := PrepareKeyDir(dir, false); err != nil {
		return "", nil, err
	}
	// CreateTemp opens a new, randomly named file exclusively with mode 0600
	f, err := os.CreateTemp(dir, "key-*.pem")
	if err != nil {
		return "", nil, fmt.Errorf("key file: %w", err)
	}
	remove := func() { _ = os.Remove(f.Name()) }
	_, werr := f.WriteString(key)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		remove()
		return "", nil, fmt.Errorf("key file: %w", werr)
	}
	return f.Name(), remove, nil
}

// PrepareKeyDir makes dir a directory only its owner can open; clear removes any key
// files left over (from a crash while a provider was being built). A symbolic link is
// refused.
func PrepareKeyDir(dir string, clear bool) error {
	if clear {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("key directory: %w", err)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("key directory: %w", err)
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("key directory: %w", err)
	}
	if !st.IsDir() {
		return fmt.Errorf("key directory %s is not a directory", dir)
	}
	if st.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("key directory: %w", err)
		}
	}
	return nil
}
