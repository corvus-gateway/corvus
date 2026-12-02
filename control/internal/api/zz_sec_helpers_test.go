package api

import (
	"net/http"
	"net/http/httptest"
)

// Helpers shared by the zz_sec_* tests (security, traffic, alerts, retention handlers).

// zsAs sends a request with the session cookie of another user (see fullEnv.as).
func (e *fullEnv) zsAs(cookie, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	e.t.Helper()
	return e.do(method, path, body, withCookie(cookie), withCSRF())
}

// zsList decodes a JSON array answer of an admin GET request.
func (e *fullEnv) zsList(path string) []map[string]any {
	e.t.Helper()
	return e.getList(path, e.cookie)
}

func zsCount(list []string, v string) int {
	n := 0
	for _, x := range list {
		if x == v {
			n++
		}
	}
	return n
}

// zsField returns the field name of the first validation error of a 422 answer.
func zsField(m map[string]any) string { return zsFirst(m).field }

// zsCode returns the code of the first validation error of a 422 answer.
func zsCode(m map[string]any) string { return zsFirst(m).code }

// zsFirst returns the first validation error of a 422 answer.
func zsFirst(m map[string]any) fieldErr {
	if f := fieldErrsOf(m); len(f) > 0 {
		return f[0]
	}
	return fieldErr{}
}

// httptestRequestFrom returns a GET request from the given remote address.
func httptestRequestFrom(remote string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = remote
	return r
}
