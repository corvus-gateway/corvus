package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/auth"
	"corvus/control/internal/sso"
	"corvus/control/internal/store"
)

func zaFields(m map[string]any) map[string]string {
	out := map[string]string{}
	for _, f := range fieldErrsOf(m) {
		out[f.field] = f.code
	}
	return out
}

func TestZZUsersCreateAndList(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()

	// every problem is reported at once
	code, m := e.call("POST", "/api/users", map[string]any{"email": "not-an-email", "role": "root", "name": strings.Repeat("n", 65), "password": "short"})
	f := zaFields(m)
	if code != 422 || f["email"] != "invalid" || f["role"] != "invalid" || f["name"] != "invalid" || f["password"] != "weak" {
		t.Fatalf("invalid user: %d %v", code, m)
	}
	if code, _ := e.call("POST", "/api/users", nil); code != 400 {
		t.Fatalf("empty body: %d", code)
	}
	// valid: email normalised, name derived from it
	m = e.must(201, "POST", "/api/users", map[string]any{"email": "  New.Op@Example.COM ", "role": "operator", "password": zaPassword})
	if m["email"] != "new.op@example.com" || m["name"] != "new.op" || m["role"] != "operator" || m["password_hash"] != nil {
		t.Fatalf("created: %v", m)
	}
	u, err := e.s.Store.UserByEmail(ctx, "new.op@example.com")
	if err != nil || !auth.CheckPassword(u.PasswordHash(), zaPassword) {
		t.Fatalf("stored user: %v", err)
	}
	// duplicate email
	code, m = e.call("POST", "/api/users", map[string]any{"email": "NEW.OP@example.com", "name": "Again", "role": "viewer", "password": zaPassword})
	if f := zaFields(m); code != 422 || f["email"] != "duplicate" {
		t.Fatalf("duplicate: %d %v", code, m)
	}
	if auditCount(t, e.s, "user.create") != 1 {
		t.Fatal("user.create not audited once")
	}

	code, list := e.callList("GET", "/api/users")
	if code != 200 || len(list) != 2 {
		t.Fatalf("list: %d %v", code, list)
	}
	for _, it := range list {
		if strings.Contains(w2s(it), "password") || strings.Contains(w2s(it), "totp") {
			t.Fatalf("secrets in user list: %v", it)
		}
	}
	// only administrators manage users
	op := e.as("operator")
	for _, r := range []struct{ method, path string }{{"GET", "/api/users"}, {"POST", "/api/users"}, {"PUT", "/api/users/1"}, {"DELETE", "/api/users/1"}, {"POST", "/api/users/1/reset-mfa"}} {
		if w, _ := e.do(r.method, r.path, map[string]any{}, withCookie(op), withCSRF()); w.Code != 403 {
			t.Fatalf("operator %s %s: %d", r.method, r.path, w.Code)
		}
	}
}

func TestZZUsersUpdate(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	op, opSess := zaUser(t, e.s, "op@example.com", "operator")
	path := fmt.Sprintf("/api/users/%d", op.ID)
	alive := func(sess string) bool {
		w, _ := e.do("GET", "/api/auth/me", nil, withCookie(sess))
		return w.Code == 200
	}

	if code, _ := e.call("PUT", path, nil); code != 400 {
		t.Fatalf("empty body: %d", code)
	}
	if code, m := e.call("PUT", "/api/users/4242", map[string]any{"name": "x"}); code != 404 || m["error"] != "not_found" {
		t.Fatalf("unknown user: %d %v", code, m)
	}
	if code, m := e.call("PUT", path, map[string]any{"role": "superuser"}); code != 422 || zaFields(m)["role"] != "invalid" {
		t.Fatalf("bad role: %d %v", code, m)
	}
	if code, m := e.call("PUT", path, map[string]any{"password": "short"}); code != 422 || zaFields(m)["password"] != "weak" {
		t.Fatalf("weak password: %d %v", code, m)
	}

	// a rename keeps the user's sessions
	m := e.must(200, "PUT", path, map[string]any{"name": "  Operator One "})
	if m["name"] != "Operator One" || m["role"] != "operator" || !alive(opSess) {
		t.Fatalf("rename: %v alive=%v", m, alive(opSess))
	}
	// a role change ends them
	m = e.must(200, "PUT", path, map[string]any{"role": "viewer"})
	if m["role"] != "viewer" || m["name"] != "Operator One" || alive(opSess) {
		t.Fatalf("role change: %v alive=%v", m, alive(opSess))
	}
	// disabling ends them too (and blocks new sessions)
	sess2 := auth.RandomToken(32)
	_ = e.s.Store.CreateSession(ctx, auth.TokenHash(sess2), op.ID, time.Hour, "", "")
	m = e.must(200, "PUT", path, map[string]any{"disabled": true})
	if m["disabled"] != true {
		t.Fatalf("disable: %v", m)
	}
	m = e.must(200, "PUT", path, map[string]any{"disabled": false})
	if m["disabled"] != false || alive(sess2) {
		t.Fatalf("enable: %v (session of the disabled account came back: %v)", m, alive(sess2))
	}
	// an administrator setting someone's password ends that user's sessions
	sess3 := auth.RandomToken(32)
	_ = e.s.Store.CreateSession(ctx, auth.TokenHash(sess3), op.ID, time.Hour, "", "")
	e.must(200, "PUT", path, map[string]any{"password": "Brand-new-passw0rd!"})
	if alive(sess3) {
		t.Fatal("session survived an administrator's password reset")
	}
	got, _ := e.s.Store.UserByID(ctx, op.ID)
	if !auth.CheckPassword(got.PasswordHash(), "Brand-new-passw0rd!") {
		t.Fatal("password not changed")
	}
	if auditCount(t, e.s, "user.password_reset") != 1 || auditCount(t, e.s, "user.update") != 5 {
		t.Fatalf("audit: reset=%d update=%d", auditCount(t, e.s, "user.password_reset"), auditCount(t, e.s, "user.update"))
	}

	// own account: no role change, no disabling, no password (that goes through the
	// account page, which asks for the current one); a name change is fine and keeps the session
	self := fmt.Sprintf("/api/users/%d", e.admin.ID)
	before, _ := e.s.Store.UserByID(ctx, e.admin.ID)
	for _, body := range []map[string]any{{"role": "viewer"}, {"disabled": true}, {"name": "Chief", "password": "Self-chosen-passw0rd"}} {
		if code, m := e.call("PUT", self, body); code != 409 || m["error"] != "conflict" || !strings.Contains(m["message"].(string), "your own") {
			t.Fatalf("self %v: %d %v", body, code, m)
		}
	}
	if after, _ := e.s.Store.UserByID(ctx, e.admin.ID); after.PasswordHash() != before.PasswordHash() || after.Name != before.Name {
		t.Fatal("rejected self update changed the account")
	}
	m = e.must(200, "PUT", self, map[string]any{"name": "Chief", "role": "admin"})
	if m["name"] != "Chief" || !alive(e.cookie) {
		t.Fatalf("self update: %v alive=%v", m, alive(e.cookie))
	}

	// another administrator can be demoted while one remains
	other, _ := zaUser(t, e.s, "admin2@example.com", "admin")
	m = e.must(200, "PUT", fmt.Sprintf("/api/users/%d", other.ID), map[string]any{"role": "operator"})
	if m["role"] != "operator" {
		t.Fatalf("demote: %v", m)
	}
}

func TestZZUsersDeleteAndResetMFA(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	viewer, vSess := zaUser(t, e.s, "v@example.com", "viewer")
	other, _ := zaUser(t, e.s, "admin2@example.com", "admin")

	if code, m := e.call("DELETE", fmt.Sprintf("/api/users/%d", e.admin.ID), nil); code != 409 || !strings.Contains(m["message"].(string), "your own account") {
		t.Fatalf("delete self: %d %v", code, m)
	}
	if code, _ := e.call("DELETE", "/api/users/4242", nil); code != 404 {
		t.Fatalf("delete unknown: %d", code)
	}
	if code, _ := e.call("POST", "/api/users/4242/reset-mfa", nil); code != 404 {
		t.Fatalf("reset unknown: %d", code)
	}
	if code, _ := e.call("POST", "/api/users/x/reset-mfa", nil); code != 400 {
		t.Fatalf("reset bad id: %d", code)
	}

	// reset MFA: off, secret gone, sessions ended
	_ = e.s.Store.SetTOTPSecret(ctx, viewer.ID, "v1:whatever")
	_ = e.s.Store.SetMFA(ctx, viewer.ID, true, []string{"h1"})
	if m := e.must(200, "POST", fmt.Sprintf("/api/users/%d/reset-mfa", viewer.ID), nil); m["status"] != "ok" {
		t.Fatalf("reset: %v", m)
	}
	got, _ := e.s.Store.UserByID(ctx, viewer.ID)
	if got.MFAEnabled || got.TOTPSecret() != "" || got.RecoveryCodes() != "[]" {
		t.Fatalf("after reset: enabled=%v secret=%q codes=%q", got.MFAEnabled, got.TOTPSecret(), got.RecoveryCodes())
	}
	if w, _ := e.do("GET", "/api/auth/me", nil, withCookie(vSess)); w.Code != 401 {
		t.Fatalf("session survived MFA reset: %d", w.Code)
	}
	if auditCount(t, e.s, "user.mfa_reset") != 1 {
		t.Fatal("reset not audited")
	}

	// delete: a viewer and another administrator (one remains)
	for _, id := range []int64{viewer.ID, other.ID} {
		if m := e.must(200, "DELETE", fmt.Sprintf("/api/users/%d", id), nil); m["status"] != "ok" {
			t.Fatalf("delete %d: %v", id, m)
		}
		if _, err := e.s.Store.UserByID(ctx, id); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("user %d still exists: %v", id, err)
		}
	}
	if auditCount(t, e.s, "user.delete") != 2 {
		t.Fatal("delete not audited")
	}
}

func TestZZLastAdminErr(t *testing.T) {
	err := lastAdminErr(store.ErrLastAdmin)
	var c conflictError
	if !errors.As(err, &c) || c.Error() != store.ErrLastAdmin.Error() {
		t.Fatalf("lastAdminErr(ErrLastAdmin) = %#v", err)
	}
	other := errors.New("boom")
	if lastAdminErr(other) != other {
		t.Fatal("other errors must pass through")
	}
}

// The name limit counts characters, not bytes: a Korean name of 64 characters is 192 bytes.
func TestZZUsersNameLimitCountsCharacters(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	ok := strings.Repeat("김", 64)
	long := strings.Repeat("김", 65)

	m := e.must(201, "POST", "/api/users", map[string]any{"email": "kim@example.com", "name": ok, "role": "viewer", "password": zaPassword})
	if m["name"] != ok {
		t.Fatalf("64 characters refused or changed: %v", m["name"])
	}
	code, m := e.call("POST", "/api/users", map[string]any{"email": "kim2@example.com", "name": long, "role": "viewer", "password": zaPassword})
	if f := zaFields(m); code != 422 || f["name"] != "invalid" {
		t.Fatalf("65 characters on create: %d %v", code, m)
	}

	u, _ := zaUser(t, e.s, "op@example.com", "operator")
	path := fmt.Sprintf("/api/users/%d", u.ID)
	if m := e.must(200, "PUT", path, map[string]any{"name": ok}); m["name"] != ok {
		t.Fatalf("64 characters on update: %v", m["name"])
	}
	code, m = e.call("PUT", path, map[string]any{"name": long})
	if f := zaFields(m); code != 422 || f["name"] != "invalid" {
		t.Fatalf("65 characters on update: %d %v", code, m)
	}
	if got, _ := e.s.Store.UserByID(ctx, u.ID); got.Name != ok {
		t.Fatalf("refused update changed the name: %q", got.Name)
	}
}

// A user whose name came from SSO (64 characters, over 64 bytes) can still be edited
// when the console sends the name back unchanged.
func TestZZUsersEditWithSSOName(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	name := strings.Repeat("김", 64)
	cl := sso.ParseClaims(map[string]any{"sub": "sub-kim", "email": "kim@example.com", "name": strings.Repeat("김", 70)})
	u, err := e.s.provisionSSOUser(ctx, "https://idp.example.com", "sub-kim", cl, "viewer")
	if err != nil || u.Name != name {
		t.Fatalf("provision: %v %q", err, u.Name)
	}
	m := e.must(200, "PUT", fmt.Sprintf("/api/users/%d", u.ID), map[string]any{"name": u.Name, "role": "operator"})
	if m["role"] != "operator" || m["name"] != name {
		t.Fatalf("role change with unchanged name: %v", m)
	}
}
