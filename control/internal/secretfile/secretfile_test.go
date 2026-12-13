package secretfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secretsDir makes a temporary directory the secrets directory.
func secretsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CORVUS_SECRETS_DIR", dir)
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// failsWith checks that v is refused with a message containing want and not the
// content of any file.
func failsWith(t *testing.T, v, want string) {
	t.Helper()
	got, err := Resolve(v)
	if err == nil {
		t.Fatalf("%s: resolved to %q, want an error", v, got)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: error %q does not mention %q", v, err, want)
	}
	if strings.Contains(err.Error(), "TOPSECRET") {
		t.Fatalf("%s: error quotes the file: %q", v, err)
	}
	if Check(v) == nil {
		t.Fatalf("%s: Check accepts what Resolve refuses", v)
	}
	if IsRef(v) {
		if p, _, err := ResolveFile(v); err == nil {
			t.Fatalf("%s: ResolveFile accepts what Resolve refuses (%s)", v, p)
		}
	}
}

func TestPlainValue(t *testing.T) {
	secretsDir(t)
	for _, v := range []string{"", "tok-123", "https://hooks.example.com/x", " file:/x", "FILE:/x"} {
		if got, err := Resolve(v); err != nil || got != v {
			t.Fatalf("%q: got %q %v", v, got, err)
		}
		if IsRef(v) {
			t.Fatalf("%q is not a reference", v)
		}
	}
}

func TestReference(t *testing.T) {
	dir := secretsDir(t)
	write(t, filepath.Join(dir, "token"), "  tok-1\n")
	ref := "file:" + filepath.Join(dir, "token")
	if got, err := Resolve(ref); err != nil || got != "tok-1" {
		t.Fatalf("got %q %v", got, err)
	}
	if err := Check(ref); err != nil {
		t.Fatal(err)
	}
	// read on every use: replacing the file changes the value
	write(t, filepath.Join(dir, "token"), "tok-2")
	if got, _ := Resolve(ref); got != "tok-2" {
		t.Fatalf("after replacing the file: %q", got)
	}
	// a subdirectory and a link that stays inside are fine (Kubernetes mounts secrets
	// as links into a ..data directory)
	if err := os.MkdirAll(filepath.Join(dir, "..data"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "..data", "hook"), "hook-secret")
	if err := os.Symlink(filepath.Join("..data", "hook"), filepath.Join(dir, "hook")); err != nil {
		t.Fatal(err)
	}
	if got, err := Resolve("file:" + filepath.Join(dir, "hook")); err != nil || got != "hook-secret" {
		t.Fatalf("link inside the directory: %q %v", got, err)
	}
}

func TestDefaultDir(t *testing.T) {
	t.Setenv("CORVUS_SECRETS_DIR", "")
	if Dir() != "/run/secrets" {
		t.Fatalf("default: %s", Dir())
	}
	failsWith(t, "file:/data/corvus.key", "must be inside /run/secrets (CORVUS_SECRETS_DIR)")
}

func TestOutsideDir(t *testing.T) {
	dir := secretsDir(t)
	other := t.TempDir()
	write(t, filepath.Join(other, "key"), "TOPSECRET")
	failsWith(t, "file:"+filepath.Join(other, "key"), "must be inside "+dir)
	failsWith(t, "file:"+dir, "must be inside")
	failsWith(t, "file:relative/name", "full path")
	failsWith(t, "file:", "full path")
}

func TestTraversal(t *testing.T) {
	dir := secretsDir(t)
	write(t, filepath.Join(filepath.Dir(dir), "key"), "TOPSECRET")
	t.Cleanup(func() { os.Remove(filepath.Join(filepath.Dir(dir), "key")) })
	failsWith(t, "file:"+dir+"/../key", "must be inside")
	failsWith(t, "file:"+dir+"/sub/../../key", "must be inside")
	// a sibling directory sharing the name as a prefix is outside too
	sibling := dir + "-x"
	if err := os.MkdirAll(sibling, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sibling) })
	write(t, filepath.Join(sibling, "key"), "TOPSECRET")
	failsWith(t, "file:"+filepath.Join(sibling, "key"), "must be inside")
}

func TestSymlinkEscape(t *testing.T) {
	dir := secretsDir(t)
	other := t.TempDir()
	write(t, filepath.Join(other, "key"), "TOPSECRET")
	if err := os.Symlink(filepath.Join(other, "key"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	failsWith(t, "file:"+filepath.Join(dir, "link"), "must be inside")
	// a linked directory leading out
	if err := os.Symlink(other, filepath.Join(dir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	failsWith(t, "file:"+filepath.Join(dir, "linkdir", "key"), "must be inside")
}

func TestEmptyFile(t *testing.T) {
	dir := secretsDir(t)
	write(t, filepath.Join(dir, "empty"), " \n\t\n")
	failsWith(t, "file:"+filepath.Join(dir, "empty"), "the file "+filepath.Join(dir, "empty")+" is empty")
}

func TestTooLarge(t *testing.T) {
	dir := secretsDir(t)
	write(t, filepath.Join(dir, "big"), "TOPSECRET"+strings.Repeat("x", MaxSize))
	failsWith(t, "file:"+filepath.Join(dir, "big"), "larger than 64 KiB")
	write(t, filepath.Join(dir, "max"), strings.Repeat("x", MaxSize))
	if _, err := Resolve("file:" + filepath.Join(dir, "max")); err != nil {
		t.Fatalf("exactly %d bytes: %v", MaxSize, err)
	}
}

func TestUnreadable(t *testing.T) {
	dir := secretsDir(t)
	failsWith(t, "file:"+filepath.Join(dir, "missing"), "the file "+filepath.Join(dir, "missing")+" cannot be read")
	if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	failsWith(t, "file:"+filepath.Join(dir, "dangling"), "cannot be read")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	failsWith(t, "file:"+filepath.Join(dir, "sub"), "is not a file")
	if os.Geteuid() != 0 { // root reads any file
		write(t, filepath.Join(dir, "locked"), "TOPSECRET")
		if err := os.Chmod(filepath.Join(dir, "locked"), 0); err != nil {
			t.Fatal(err)
		}
		failsWith(t, "file:"+filepath.Join(dir, "locked"), "cannot be read")
	}
}

// Corvus's own start-up secrets in the secrets directory cannot be referenced, also not
// through a second link to the same file.
func TestOwnSecretRefused(t *testing.T) {
	dir := secretsDir(t)
	db := filepath.Join(dir, "corvus_db_url")
	write(t, db, "TOPSECRET")
	t.Setenv("CORVUS_DB_URL_FILE", db)
	failsWith(t, Prefix+db, "Corvus's own settings")
	alias := filepath.Join(dir, "alias")
	if err := os.Link(db, alias); err != nil {
		t.Skip("hard links not supported:", err)
	}
	failsWith(t, Prefix+alias, "Corvus's own settings")
	other := filepath.Join(dir, "slack")
	write(t, other, "https://hooks.example/x")
	if v, err := Resolve(Prefix + other); err != nil || v != "https://hooks.example/x" {
		t.Fatalf("other secret: %q %v", v, err)
	}
}

// ResolveFile returns the real path behind a reference (a link inside the directory
// is followed) and the content, and refuses plain values.
func TestResolveFile(t *testing.T) {
	dir := secretsDir(t)
	write(t, filepath.Join(dir, "key"), "KEY\n")
	if err := os.Symlink(filepath.Join(dir, "key"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(filepath.Join(dir, "key"))
	for _, name := range []string{"key", "link"} {
		p, content, err := ResolveFile("file:" + filepath.Join(dir, name))
		if err != nil || p != real || content != "KEY" {
			t.Fatalf("%s: got %q %q %v", name, p, content, err)
		}
	}
	if _, _, err := ResolveFile("KEY"); err == nil {
		t.Fatal("a plain value is not a file reference")
	}
}
