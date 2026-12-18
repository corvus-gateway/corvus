package traffic

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGatewayLogDrops(t *testing.T) {
	c := New()
	now := time.Unix(1_800_000_000, 0)
	if got := c.NoteGatewayLogDrops("e1", 5, now); got != 5 {
		t.Fatalf("first count is new: %d", got)
	}
	if got := c.NoteGatewayLogDrops("e1", 5, now.Add(15*time.Second)); got != 0 {
		t.Fatalf("unchanged: %d", got)
	}
	if got := c.NoteGatewayLogDrops("e1", 12, now.Add(2*time.Minute)); got != 7 {
		t.Fatalf("increase: %d", got)
	}
	// the gateway restarted: a new epoch counts from zero
	if got := c.NoteGatewayLogDrops("e2", 3, now.Add(3*time.Minute)); got != 3 {
		t.Fatalf("new epoch: %d", got)
	}
	// a smaller count in the same epoch (should not happen) is taken as a new start
	if got := c.NoteGatewayLogDrops("e2", 1, now.Add(4*time.Minute)); got != 1 {
		t.Fatalf("smaller count: %d", got)
	}
	recent, total := c.GatewayLogDrops(5*time.Minute, now.Add(4*time.Minute))
	if recent != 16 || total != 16 {
		t.Fatalf("5 min: recent %d total %d", recent, total)
	}
	recent, _ = c.GatewayLogDrops(2*time.Minute, now.Add(4*time.Minute))
	if recent != 4 {
		t.Fatalf("last 2 minutes: %d", recent)
	}
	recent, total = c.GatewayLogDrops(time.Hour, now.Add(2*time.Hour))
	if recent != 0 || total != 16 {
		t.Fatalf("an hour later: recent %d total %d", recent, total)
	}
}

func TestPollLogDrops(t *testing.T) {
	count := `{"dropped":40,"epoch":"1.000-7"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Corvus-Status-Key") != "k" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(count))
	}))
	defer srv.Close()
	c := New()
	now := time.Now()
	if err := c.pollLogDrops(context.Background(), srv.Client(), srv.URL, "wrong", now); err == nil {
		t.Fatal("refused request not reported")
	}
	if err := c.pollLogDrops(context.Background(), srv.Client(), srv.URL, "k", now); err != nil {
		t.Fatal(err)
	}
	count = `{"dropped":41,"epoch":"1.000-7"}`
	if err := c.pollLogDrops(context.Background(), srv.Client(), srv.URL, "k", now); err != nil {
		t.Fatal(err)
	}
	if recent, total := c.GatewayLogDrops(time.Minute, now); recent != 41 || total != 41 {
		t.Fatalf("recent %d total %d", recent, total)
	}
}
