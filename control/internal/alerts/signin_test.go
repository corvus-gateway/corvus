package alerts

import (
	"context"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/signin"
)

type fakeSignin struct {
	fails  map[string]int
	events []signin.Event
}

func (f *fakeSignin) Failures(time.Duration, time.Time) map[string]int { return f.fails }
func (f *fakeSignin) DrainEvents() []signin.Event {
	e := f.events
	f.events = nil
	return e
}

// Login pages with many failed sign-ins (from any number of clients) raise an alert per
// host; an authenticator registered or a recovery code used is reported once.
func TestSigninAlerts(t *testing.T) {
	e, _, h, _ := setup(t)
	ctx := context.Background()
	t0 := time.Now()
	src := &fakeSignin{fails: map[string]int{"photos.example.com": 25, "quiet.example.com": 3}}
	e.Src.Signin = src
	evalWait(e, ctx, t0)
	if h.n() != 1 {
		t.Fatalf("failures: %d messages", h.n())
	}
	att := func(i int) map[string]any {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.msgs[i]["attachments"].([]any)[0].(map[string]any)
	}
	if m := att(0); !strings.Contains(m["title"].(string), "Repeated login page failures · photos.example.com") || !strings.Contains(m["text"].(string), "25 failed") {
		t.Fatalf("message: %v", m)
	}
	src.events = []signin.Event{{Kind: signin.EventEnrolled, User: "anna", Host: "photos.example.com", Client: "192.0.2.1", Time: t0}}
	evalWait(e, ctx, t0.Add(30*time.Second))
	if h.n() != 2 {
		t.Fatalf("enrolment: %d messages", h.n())
	}
	if m := att(1); !strings.Contains(m["title"].(string), "Two-step sign-in enrolled · anna") {
		t.Fatalf("message: %v", m)
	}
	evalWait(e, ctx, t0.Add(time.Minute))
	if h.n() != 2 {
		t.Fatalf("event repeated: %d", h.n())
	}
}
