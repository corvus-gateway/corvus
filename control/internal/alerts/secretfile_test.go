package alerts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"corvus/control/internal/seal"
	"corvus/control/internal/store"
)

// Channel secrets can be file references: they are read at every delivery, so
// replacing the file changes the signing key (or the URL) without saving the channel.
func TestChannelSecretFileReference(t *testing.T) {
	e, _, _, _ := setup(t)
	ctx := context.Background()
	var mu sync.Mutex
	var valid []bool // per delivery: signed with the key of the moment
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(r.Header.Get("X-Corvus-Timestamp") + "." + string(body)))
		valid = append(valid, r.Header.Get("X-Corvus-Signature") == "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	t.Setenv("CORVUS_SECRETS_DIR", dir)
	put := func(name, v string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return "file:" + filepath.Join(dir, name)
	}
	tgt, _ := json.Marshal(Target{URL: put("url", srv.URL+"/hook"), Secret: put("hmac", "key-1")})
	sealed, _ := seal.Seal(e.Key, string(tgt))
	c := store.AlertChannel{Name: "hook", Kind: "webhook", Target: sealed, Enabled: true, MinSeverity: "info"}
	if err := e.Store.SaveAlertChannel(ctx, &c); err != nil {
		t.Fatal(err)
	}

	for i, k := range []string{"key-1", "key-2"} {
		put("hmac", k)
		mu.Lock()
		key = k
		mu.Unlock()
		if res := e.Test(ctx, c); !res.OK {
			t.Fatalf("delivery %d: %+v", i, res)
		}
		mu.Lock()
		ok := len(valid) == i+1 && valid[i]
		mu.Unlock()
		if !ok {
			t.Fatalf("delivery %d not signed with %s", i, k)
		}
	}

	// a URL read from a file is checked like one entered in the console
	put("url", "http://localhost/hook")
	if res := e.Test(ctx, c); res.OK || !strings.Contains(res.Error, "loopback") {
		t.Fatalf("loopback URL from a file: %+v", res)
	}
	// an unreadable file fails the delivery with a message naming it
	put("url", srv.URL+"/hook")
	_ = os.Remove(filepath.Join(dir, "hmac"))
	if res := e.Test(ctx, c); res.OK || !strings.Contains(res.Error, "secret: the file "+filepath.Join(dir, "hmac")+" cannot be read") {
		t.Fatalf("missing file: %+v", res)
	}
	if got := Hint("webhook", Target{URL: "file:/run/secrets/hook"}); got != "file:/run/secrets/hook" {
		t.Fatalf("hint of a URL reference: %q", got)
	}
}
