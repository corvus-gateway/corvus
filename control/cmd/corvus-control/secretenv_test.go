package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Credentials in the environment can come from a file instead (KEY_FILE, the Docker
// secrets convention): the file's content is used, replacing the file changes the value
// at the next start, and ambiguous or unusable settings stop the start with a message
// that names the variable but never the secret.
func TestSecretEnv(t *testing.T) {
	const key = "CORVUS_TEST_SECRET"
	dir := t.TempDir()
	file := filepath.Join(dir, "secret")
	set := func(v, f string) {
		t.Setenv(key, v)
		t.Setenv(key+"_FILE", f)
	}

	set("", "")
	if v, err := secretEnv(key, "default"); err != nil || v != "default" {
		t.Fatalf("unset: %q %v", v, err)
	}
	set("  from-env \n", "")
	if v, err := secretEnv(key, "default"); err != nil || v != "from-env" {
		t.Fatalf("env: %q %v", v, err)
	}

	if err := os.WriteFile(file, []byte("postgres://corvus:s3cret@db:5432/corvus\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	set("", file)
	if v, err := secretEnv(key, "default"); err != nil || v != "postgres://corvus:s3cret@db:5432/corvus" {
		t.Fatalf("file: %q %v", v, err)
	}
	// rotation: a new file content is the new value, no rebuild
	if err := os.WriteFile(file, []byte("postgres://corvus:n3w@db:5432/corvus"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v, _ := secretEnv(key, ""); !strings.Contains(v, ":n3w@") {
		t.Fatalf("rotated file not read: %q", v)
	}

	set("from-env", file)
	if _, err := secretEnv(key, ""); err == nil || !strings.Contains(err.Error(), "both set") || strings.Contains(err.Error(), "n3w") || strings.Contains(err.Error(), "from-env") {
		t.Fatalf("both set: %v", err)
	}
	set("", filepath.Join(dir, "missing"))
	if _, err := secretEnv(key, "default"); err == nil || !strings.Contains(err.Error(), key+"_FILE") {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.WriteFile(file, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	set("", file)
	if _, err := secretEnv(key, "default"); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty file: %v", err)
	}
}
