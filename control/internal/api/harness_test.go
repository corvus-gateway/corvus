package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/auth"
	"corvus/control/internal/compiler"
	"corvus/control/internal/deploy"
	"corvus/control/internal/traffic"
)

// fakeGW accepts every configuration, except one containing "REJECT" (so tests can
// provoke config_rejected through advanced configuration).
type fakeGW struct{ reloads int }

func (f *fakeGW) Test(_ context.Context, conf string) (string, error) {
	b, err := os.ReadFile(conf)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(conf)
	hosts, _ := filepath.Glob(filepath.Join(dir, "hosts", "*.conf"))
	for _, h := range hosts {
		hb, _ := os.ReadFile(h)
		b = append(b, hb...)
	}
	if strings.Contains(string(b), "REJECT") {
		return "nginx: [emerg] unknown directive \"REJECT\"\nnginx: configuration file test failed", errRejected
	}
	return "", nil
}
func (f *fakeGW) Reload() error { f.reloads++; return nil }

type rejectErr struct{}

func (rejectErr) Error() string { return "exit status 1" }

var errRejected = rejectErr{}

// fullEnv is a testEnv whose server can deploy: a real store, compiler and deployer with
// a runner that accepts the configuration. Requests go through the whole handler chain
// (authentication, CSRF, role checks).
type fullEnv struct {
	*testEnv
	runner *fakeGW
	dir    string
}

func newFullEnv(t *testing.T) *fullEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("deployments need POSIX symlinks; run on Linux")
	}
	e := newTestEnv(t)
	dir := t.TempDir()
	p := compiler.Paths{DataDir: filepath.ToSlash(dir), LuaDir: "/opt/corvus/lua", HTMLDir: "/opt/corvus/html", MimeTypes: "mime.types",
		Resolver: "127.0.0.11", HTTPPort: 80, HTTPSPort: 443, StatusPort: 9180, ACMEPort: 9181, DefaultCert: "/data/certs/default"}
	r := &fakeGW{}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	e.s.Deployer = &deploy.Deployer{Store: e.s.Store, Compiler: &compiler.Compiler{P: p}, Runner: r, Dir: filepath.Join(dir, "nginx")}
	e.s.Paths = p
	e.s.DataKey = key
	e.s.Limiter = auth.NewLimiter(1000, time.Minute)
	e.s.AcctLimiter = auth.NewLimiter(1000, time.Minute)
	e.s.MFA = auth.NewMFAChallenges()
	if e.s.Traffic == nil {
		e.s.Traffic = traffic.New()
	}
	e.h = e.s.Handler()
	return &fullEnv{testEnv: e, runner: r, dir: dir}
}

// call sends an authenticated API request as the admin and returns the status code and
// the decoded JSON body (nil when the body is not a JSON object).
func (e *fullEnv) call(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	w, m := e.do(method, path, body, withCookie(e.cookie), withCSRF())
	return w.Code, m
}

// callList is call for endpoints that answer with a JSON array.
func (e *fullEnv) callList(method, path string) (int, []any) {
	e.t.Helper()
	w, _ := e.do(method, path, nil, withCookie(e.cookie), withCSRF())
	var l []any
	_ = json.Unmarshal(w.Body.Bytes(), &l)
	return w.Code, l
}

// must fails the test unless the request returns want.
func (e *fullEnv) must(want int, method, path string, body any) map[string]any {
	e.t.Helper()
	w, m := e.do(method, path, body, withCookie(e.cookie), withCSRF())
	if w.Code != want {
		e.t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return m
}

// as returns a session cookie for a new user with the given role.
func (e *fullEnv) as(role string) string {
	e.t.Helper()
	return e.session(role+"@example.com", role)
}

// getList sends a GET request with the given session cookie and decodes the JSON array
// it answers with.
func (e *testEnv) getList(path, cookie string) []map[string]any {
	e.t.Helper()
	w, _ := e.do("GET", path, nil, withCookie(cookie))
	if w.Code != 200 {
		e.t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
	}
	var out []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		e.t.Fatalf("GET %s: not a JSON array: %s", path, w.Body)
	}
	return out
}

// objOf returns m[key] as an object.
func objOf(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	o, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("no object %q in %v", key, m)
	}
	return o
}

// fieldErr is one validation error of a 422 answer.
type fieldErr struct{ field, code string }

// fieldErrsOf returns the validation errors of a 422 answer, in order.
func fieldErrsOf(m map[string]any) []fieldErr {
	var out []fieldErr
	l, _ := m["fields"].([]any)
	for _, f := range l {
		fm, _ := f.(map[string]any)
		field, _ := fm["field"].(string)
		code, _ := fm["code"].(string)
		out = append(out, fieldErr{field, code})
	}
	return out
}

// auditActions returns the audit log actions, newest first.
func auditActions(t *testing.T, e *testEnv) []string {
	t.Helper()
	list, err := e.s.Store.ListAudit(context.Background(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(list))
	for _, a := range list {
		out = append(out, a.Action)
	}
	return out
}

// auditCount counts the audit entries with action.
func auditCount(t *testing.T, s *Server, action string) int {
	t.Helper()
	list, err := s.Store.ListAudit(context.Background(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, a := range list {
		if a.Action == action {
			n++
		}
	}
	return n
}

// id reads a numeric "id" from a decoded object. Mutations answer with the object under
// its kind (e.g. {"proxy_host": {...}, "version": {...}}).
func id(m map[string]any) int64 {
	if v, ok := m["id"].(float64); ok {
		return int64(v)
	}
	return 0
}

func TestHarnessDeploys(t *testing.T) {
	e := newFullEnv(t)
	m := e.must(201, "POST", "/api/proxy-hosts", map[string]any{
		"domains": []string{"app.example.com"}, "forward_scheme": "http", "forward_host": "app", "forward_port": 8080,
	})
	ph, _ := m["proxy_host"].(map[string]any)
	if id(ph) == 0 {
		t.Fatalf("no id in %v", m)
	}
	if e.runner.reloads == 0 {
		t.Fatal("no reload")
	}
}
