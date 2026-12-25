package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"corvus/control/internal/auth"
	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// requireRole wraps a handler so only users with at least role min may call it.
func (s *Server) requireRole(min string, next http.HandlerFunc) http.Handler {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r)
		if !store.RoleAtLeast(u.Role, min) {
			s.audit(r, "auth.forbidden", r.Method+" "+r.URL.Path, map[string]string{"role": u.Role, "required": min})
			writeErr(w, http.StatusForbidden, "forbidden", "you do not have permission for this action")
			return
		}
		next(w, r)
	})
}

// maxUserName is the longest console user name, counted in characters (runes), not bytes:
// a name in Korean or another non-ASCII script takes 2-4 bytes per character.
const maxUserName = 64

// userNameTooLong reports whether name is over maxUserName characters.
func userNameTooLong(name string) bool {
	return utf8.RuneCountInString(name) > maxUserName
}

var errUserNameTooLong = validate.FieldError{Field: "name", Code: "invalid", Message: "name must be at most 64 characters"}

type userInput struct {
	Email    string  `json:"email"`
	Name     *string `json:"name"` // update: omitted = unchanged, "" = no name (the email is shown)
	Role     string  `json:"role"`
	Password string  `json:"password"`
	Disabled *bool   `json:"disabled"`
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListUsers(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if !decode(w, r, &in) {
		return
	}
	var errs validate.Errors
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !emailOK(in.Email) {
		errs = append(errs, validate.FieldError{Field: "email", Code: "invalid", Message: "a valid email is required"})
	}
	if !store.ValidRole(in.Role) {
		errs = append(errs, validate.FieldError{Field: "role", Code: "invalid", Message: "role must be admin, operator or viewer"})
	}
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if name == "" {
		name = strings.SplitN(in.Email, "@", 2)[0]
	}
	if userNameTooLong(name) {
		errs = append(errs, errUserNameTooLong)
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		errs = append(errs, validate.FieldError{Field: "password", Code: "weak", Message: err.Error()})
	}
	if len(errs) > 0 {
		fail(w, errs)
		return
	}
	u, err := s.Store.CreateUser(r.Context(), in.Email, name, hash, in.Role)
	if err != nil {
		if store.IsUnique(err) {
			fail(w, validate.Errors{{Field: "email", Code: "duplicate", Message: "a user with this email already exists"}})
			return
		}
		fail(w, err)
		return
	}
	s.audit(r, "user.create", u.Email, map[string]string{"role": u.Role})
	writeJSON(w, 201, u)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in userInput
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	me := userFrom(r)
	u, err := s.Store.UserByID(ctx, id)
	if err != nil {
		fail(w, err)
		return
	}
	role, disabled, name := u.Role, u.Disabled, u.Name
	if in.Role != "" {
		if !store.ValidRole(in.Role) {
			fail(w, validate.Errors{{Field: "role", Code: "invalid", Message: "role must be admin, operator or viewer"}})
			return
		}
		role = in.Role
	}
	if in.Disabled != nil {
		disabled = *in.Disabled
	}
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if userNameTooLong(name) {
			fail(w, validate.Errors{errUserNameTooLong})
			return
		}
	}
	if id == me.ID && (role != u.Role || disabled) {
		fail(w, conflictError{"you cannot change your own role or disable your own account"})
		return
	}
	if id == me.ID && in.Password != "" {
		// your own password is changed on the account page, which asks for the current
		// password and signs out your other sessions
		fail(w, conflictError{"change your own password on the account page"})
		return
	}
	// Keep at least one active administrator.
	if u.Role == "admin" && !u.Disabled && (role != "admin" || disabled) {
		if n, err := s.Store.CountActiveAdmins(ctx, id); err != nil || n == 0 {
			fail(w, conflictError{"at least one active administrator is required"})
			return
		}
	}
	revoke := role != u.Role || (disabled && !u.Disabled) || in.Password != ""
	hash := ""
	if in.Password != "" {
		if hash, err = auth.HashPassword(in.Password); err != nil {
			fail(w, validate.Errors{{Field: "password", Code: "weak", Message: err.Error()}})
			return
		}
	}
	// One transaction: a failure anywhere (e.g. the last administrator check) leaves the
	// password, the API tokens and the sessions as they were, and a change never
	// succeeds while sessions of the old role or password survive.
	var tokensRevoked int64
	if err := s.Store.KeepingAdmin(ctx, func(tx *store.Store) error {
		if hash != "" {
			if err := tx.UpdatePassword(ctx, id, hash); err != nil {
				return err
			}
			// an administrator resets someone's password when the account may be in
			// the wrong hands: the API tokens it created end too, like its sessions
			n, err := tx.DeleteUserAPITokens(ctx, id)
			if err != nil {
				return err
			}
			tokensRevoked = n
		}
		if err := tx.UpdateUser(ctx, id, name, role, disabled); err != nil {
			return err
		}
		if revoke {
			return tx.DeleteUserSessions(ctx, id) // new role / disabled / new password take effect immediately
		}
		return nil
	}); err != nil {
		fail(w, lastAdminErr(err))
		return
	}
	if hash != "" {
		var detail any
		if tokensRevoked > 0 {
			detail = map[string]any{"tokens_revoked": tokensRevoked}
		}
		s.audit(r, "user.password_reset", u.Email, detail)
	}
	s.audit(r, "user.update", u.Email, map[string]any{"role": map[string]string{"before": u.Role, "after": role}, "disabled": disabled})
	nu, _ := s.Store.UserByID(ctx, id)
	writeJSON(w, 200, nu)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if id == userFrom(r).ID {
		fail(w, conflictError{"you cannot delete your own account"})
		return
	}
	u, err := s.Store.UserByID(ctx, id)
	if err != nil {
		fail(w, err)
		return
	}
	if u.Role == "admin" && !u.Disabled {
		if n, err := s.Store.CountActiveAdmins(ctx, id); err != nil || n == 0 {
			fail(w, conflictError{"at least one active administrator is required"})
			return
		}
	}
	if err := s.Store.KeepingAdmin(ctx, func(tx *store.Store) error {
		return tx.DeleteUser(ctx, id) // sessions cascade
	}); err != nil {
		fail(w, lastAdminErr(err))
		return
	}
	s.audit(r, "user.delete", u.Email, nil)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) resetUserMFA(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u, err := s.Store.UserByID(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	// together: the reset must not report success while the user's sessions survive
	if err := s.Store.WithTx(r.Context(), func(tx *store.Store) error {
		if err := tx.SetMFA(r.Context(), id, false, nil); err != nil {
			return err
		}
		return tx.DeleteUserSessions(r.Context(), id)
	}); err != nil {
		fail(w, err)
		return
	}
	s.audit(r, "user.mfa_reset", u.Email, nil)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// resetUserSSO removes a user's SSO links: the next SSO sign-in links the user again
// under the rules of a first sign-in (verified email, see ssoUser).
func (s *Server) resetUserSSO(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u, err := s.Store.UserByID(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	n, err := s.Store.DeleteUserIdentities(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	s.audit(r, "user.sso_unlinked", u.Email, map[string]int64{"links": n})
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// advancedAllowed: only administrators may change a proxy host's advanced nginx
// configuration (it is raw gateway configuration).
func advancedAllowed(r *http.Request, before, after string) error {
	if strings.TrimSpace(before) == strings.TrimSpace(after) || store.RoleAtLeast(userFrom(r).Role, "admin") {
		return nil
	}
	return validate.Errors{{Field: "advanced_config", Code: "forbidden", Message: fmt.Sprintf("only administrators can change the advanced configuration")}}
}

// locationsAdvancedAllowed: the same for the advanced configuration of custom locations
// (compared by path; other location fields may be changed by operators). Setting,
// changing or clearing a snippet is an administrator action, and so is removing
// (or moving) a location that carries one.
func locationsAdvancedAllowed(r *http.Request, before, after []store.Location) error {
	if store.RoleAtLeast(userFrom(r).Role, "admin") {
		return nil
	}
	was := map[string]string{}
	for _, l := range before {
		was[strings.TrimSpace(l.Path)] = strings.TrimSpace(l.AdvancedConfig)
	}
	const msg = "only administrators can change the advanced configuration"
	var errs validate.Errors
	kept := map[string]bool{}
	for i, l := range after {
		path := strings.TrimSpace(l.Path)
		kept[path] = true
		if strings.TrimSpace(l.AdvancedConfig) != was[path] {
			errs = append(errs, validate.FieldError{Field: fmt.Sprintf("locations[%d].advanced_config", i), Code: "forbidden", Message: msg})
		}
	}
	for _, l := range before {
		if path := strings.TrimSpace(l.Path); was[path] != "" && !kept[path] {
			errs = append(errs, validate.FieldError{Field: "locations", Code: "forbidden",
				Message: fmt.Sprintf("only administrators can remove the location %s: it has an advanced configuration", path)})
		}
	}
	return errs.OrNil()
}

// lastAdminErr turns store.ErrLastAdmin into a 409 like the up-front check.
func lastAdminErr(err error) error {
	if errors.Is(err, store.ErrLastAdmin) {
		return conflictError{err.Error()}
	}
	return err
}
