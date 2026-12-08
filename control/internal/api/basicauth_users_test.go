package api

import (
	"strings"
	"testing"

	"corvus/control/internal/validate"
)

// The two user forms must name the offending row. A generic message makes a
// wrong password impossible to find once several users are configured.
func TestBasicAuthUserErrorMessages(t *testing.T) {
	for _, tc := range []struct {
		name, username, password, code, want string
	}{
		{"empty name", "  ", "longenough", "invalid", "enter a user name for every user, or remove the empty row"},
		{"short password", "bob", "short", "weak", `the password for "bob" must be at least 8 characters`},
		{"long password", "alice", strings.Repeat("x", 73), "too_long", `the password for "alice" must be at most 72 bytes`},
		{"no password", "carol", "", "password_required", `a password is required for new user "carol"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := basicAuthUserError(tc.username, tc.password, "basic_auth", nil)
			e, ok := err.(validate.Errors)
			if !ok {
				t.Fatalf("error type = %T, want validate.Errors", err)
			}
			errs := e
			if len(errs) != 1 {
				t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
			}
			if errs[0].Field != "basic_auth" || errs[0].Code != tc.code {
				t.Errorf("field/code = %q/%q, want basic_auth/%s", errs[0].Field, errs[0].Code, tc.code)
			}
			if errs[0].Message != tc.want {
				t.Errorf("message = %q, want %q", errs[0].Message, tc.want)
			}
		})
	}
}

func TestBasicAuthUserErrorKeepsExistingHash(t *testing.T) {
	// An empty password means "keep the current one" and must not be reported
	// as a new user without a password.
	entry, err := basicAuthUserError("bob", "", "basic_auth", map[string]string{"bob": "$apr1$stored"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry.Username != "bob" || entry.PasswordHash != "$apr1$stored" {
		t.Errorf("entry = %+v, want bob with the stored hash", entry)
	}
}
