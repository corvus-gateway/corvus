// Package secretfile lets an administrator enter a secret in the console as a
// reference to a file instead of the value itself: "file:/run/secrets/name". The
// reference is stored (sealed, like any other secret) and the file is read each time
// the secret is used, so replacing the file (a Docker or Kubernetes secret) rotates the
// secret without a restart.
//
// Only files inside one directory can be referenced: CORVUS_SECRETS_DIR, by default
// /run/secrets (where Docker mounts secrets; on Kubernetes, mount the Secret volume below
// it or set the variable to its mountPath). Otherwise an administrator
// could point a webhook secret or DNS token at the data key or a certificate key and
// have it sent to a server of their choosing. Error messages name the file but never
// quote its content. Corvus's own start-up secrets (OwnSecretEnvs), which the docs also
// suggest mounting in /run/secrets, cannot be referenced.
package secretfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Prefix marks a secret value that is a file reference.
const Prefix = "file:"

// MaxSize is the largest secret file that is read.
const MaxSize = 64 << 10

// DefaultDir is the directory secret files must be in unless CORVUS_SECRETS_DIR is set.
const DefaultDir = "/run/secrets"

// Dir returns the directory secret files must be in (read on every call, so tests
// can set it).
func Dir() string {
	if d := strings.TrimSpace(os.Getenv("CORVUS_SECRETS_DIR")); d != "" {
		return filepath.Clean(d)
	}
	return DefaultDir
}

// OwnSecretEnvs name the files that hold Corvus's own start-up secrets (see secretEnv in
// corvus-control). They may sit in the secrets directory but must never be readable as a
// console secret: an administrator could otherwise send the database URL or the Redis
// password to a server of their choosing.
var OwnSecretEnvs = []string{"CORVUS_DB_URL_FILE", "CORVUS_REDIS_PASSWORD_FILE", "CORVUS_SETUP_TOKEN_FILE"}

// IsRef reports whether v is a file reference.
func IsRef(v string) bool {
	return strings.HasPrefix(v, Prefix)
}

// Resolve returns v unchanged when it is not a file reference, and otherwise the
// content of the referenced file without surrounding white space.
func Resolve(v string) (string, error) {
	if !IsRef(v) {
		return v, nil
	}
	_, content, err := read(strings.TrimSpace(strings.TrimPrefix(v, Prefix)))
	return content, err
}

// ResolveFile checks the file reference v as Resolve does and returns the real path of
// the file (symbolic links followed, inside the secrets directory) and its content, for
// a library that takes a key file path rather than the key.
func ResolveFile(v string) (path, content string, err error) {
	if !IsRef(v) {
		return "", "", errors.New("not a file reference")
	}
	return read(strings.TrimSpace(strings.TrimPrefix(v, Prefix)))
}

// Check validates v as Resolve does, for save time; a value that is not a reference is
// always valid.
func Check(v string) error {
	_, err := Resolve(v)
	return err
}

func read(path string) (target, content string, err error) {
	dir := Dir()
	if !filepath.IsAbs(path) {
		return "", "", fmt.Errorf("a secret file must be given with its full path, such as %s%s", Prefix, filepath.Join(dir, "name"))
	}
	path = filepath.Clean(path)
	outside := fmt.Errorf("secret files must be inside %s (CORVUS_SECRETS_DIR)", dir)
	if !inside(path, dir) {
		return "", "", outside
	}
	// a symbolic link must not lead out of the directory; the directory itself may be
	// one (as the temporary directory is on some systems), so the resolved paths are compared
	target, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", unreadable(path, err)
	}
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	if !inside(target, dir) {
		return "", "", outside
	}
	f, err := os.Open(target)
	if err != nil {
		return "", "", unreadable(path, err)
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil {
		return "", "", unreadable(path, err)
	} else if !st.Mode().IsRegular() {
		return "", "", fmt.Errorf("%s is not a file", path)
	} else if ownSecret(st) {
		return "", "", fmt.Errorf("%s holds one of Corvus's own settings and cannot be used as a console secret", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return "", "", unreadable(path, err)
	}
	if len(b) > MaxSize {
		return "", "", fmt.Errorf("the file %s is larger than %d KiB", path, MaxSize>>10)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", "", fmt.Errorf("the file %s is empty", path)
	}
	return target, v, nil
}

// ownSecret reports whether st is the file of one of Corvus's own start-up secrets.
func ownSecret(st os.FileInfo) bool {
	for _, env := range OwnSecretEnvs {
		if p := strings.TrimSpace(os.Getenv(env)); p != "" {
			if pst, err := os.Stat(p); err == nil && os.SameFile(st, pst) {
				return true
			}
		}
	}
	return false
}

// inside reports whether path (clean and absolute) is below dir.
func inside(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// unreadable describes a failed read by the entered path and the cause: a
// *fs.PathError would name the path the links lead to instead.
func unreadable(path string, err error) error {
	var perr *fs.PathError
	if errors.As(err, &perr) {
		err = perr.Err
	}
	return fmt.Errorf("the file %s cannot be read: %v", path, err)
}
