package api

import (
	"fmt"
	"strings"

	"corvus/control/internal/auth"
	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// basicAuthUserError validates one user row and returns the hash to store.
// Both the proxy-host password form and the access-list user form call this,
// so the messages stay the same, including which user is at fault.
func basicAuthUserError(username, password, field string, old map[string]string) (store.AccessListUser, error) {
	name := strings.TrimSpace(username)
	if name == "" {
		return store.AccessListUser{}, validate.Errors{{Field: field, Code: "invalid", Message: "enter a user name for every user, or remove the empty row"}}
	}
	hash := old[name]
	if password != "" {
		if len(password) < 8 {
			return store.AccessListUser{}, validate.Errors{{Field: field, Code: "weak", Message: fmt.Sprintf("the password for %q must be at least 8 characters", name)}}
		}
		if len(password) > 72 {
			return store.AccessListUser{}, validate.Errors{{Field: field, Code: "too_long", Message: fmt.Sprintf("the password for %q must be at most 72 bytes", name)}}
		}
		h, err := auth.HtpasswdHash(password)
		if err != nil {
			return store.AccessListUser{}, err
		}
		hash = h
	}
	if hash == "" {
		return store.AccessListUser{}, validate.Errors{{Field: field, Code: "password_required", Message: fmt.Sprintf("a password is required for new user %q", name)}}
	}
	return store.AccessListUser{Username: name, PasswordHash: hash}, nil
}
