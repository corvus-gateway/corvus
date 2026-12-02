package alerts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// An alert webhook over HTTPS whose certificate is not from a trusted CA is never
// delivered: the TLS handshake fails, so the request (the webhook URL with its token,
// the signature, the message) is not sent. Over the same server with plain trust in the
// test client it would arrive, which the second half shows.
func TestWebhookCertificateVerified(t *testing.T) {
	allowLoopback.Store(true)
	t.Cleanup(func() { allowLoopback.Store(false) })
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()

	err := Send(context.Background(), "webhook", Target{URL: srv.URL + "/hook/secret-token", Secret: "k"}, Message{Rule: "r", Title: "t", Status: "test"})
	if err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("self-signed webhook endpoint must be refused with a certificate error: %v", err)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("the error leaks the webhook path: %v", err)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("%d request(s) reached an endpoint whose certificate failed verification", n)
	}
	if tr := client.Transport.(*http.Transport); tr.TLSClientConfig != nil && tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("the alert client must verify certificates")
	}

	// same endpoint, trusted: the request arrives (so the zero above is the verification)
	if _, err := srv.Client().Post(srv.URL+"/hook", "application/json", strings.NewReader("{}")); err != nil || hits.Load() != 1 {
		t.Fatalf("control request: %v, hits %d", err, hits.Load())
	}
}
