package feeds

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"corvus/control/internal/store"
)

// List feeds are fetched over https only, and the server's certificate is verified: a
// feed server with a certificate that no trusted CA issued is never asked for the list.
func TestFeedCertificateVerified(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("192.0.2.1\n"))
	}))
	defer srv.Close()
	// reachable (the private-address guard is lifted for 127.0.0.1) but its CA is not trusted
	c, err := TestClient([]string{"127.0.0.1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(), c, srv.URL+"/l", store.ListKindIP); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("untrusted feed certificate must be refused: %v", err)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("%d request(s) reached a feed server whose certificate failed verification", n)
	}
	if _, err := Fetch(context.Background(), c, strings.Replace(srv.URL, "https://", "http://", 1)+"/l", store.ListKindIP); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("plain http feed must be refused: %v", err)
	}
}
