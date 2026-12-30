package autoban

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
	"corvus/control/internal/traffic"
)

func setup(t *testing.T) (*Service, *traffic.Collector, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "corvus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	tc := traffic.New()
	return &Service{Store: st, Traffic: tc}, tc, st
}

func attacks(tc *traffic.Collector, ip string, n int, at time.Time) {
	for i := 0; i < n; i++ {
		tc.Add(&traffic.Record{T: float64(at.Unix()) - float64(i), H: "shop.example.com", U: "/x", S: 403, IP: ip, X: "sqli"})
	}
}

func TestAutoBanThresholdExemptAndEscalation(t *testing.T) {
	s, tc, st := setup(t)
	ctx := context.Background()
	set := DefaultSettings()
	set.Exempt = []string{"10.0.0.0/8"}
	if err := Validate(&set); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(set)
	_ = st.SetMeta(ctx, "autoban", string(raw))

	now := time.Now()
	attacks(tc, "203.0.113.5", 25, now) // over threshold
	attacks(tc, "198.51.100.7", 5, now) // under threshold
	attacks(tc, "10.1.2.3", 50, now)    // exempt network
	got := s.Evaluate(ctx, now)
	if len(got) != 1 || got[0] != "203.0.113.5" {
		t.Fatalf("banned %v", got)
	}
	b, err := st.BanByIP(ctx, "203.0.113.5")
	if err != nil || b.Source != "auto" || b.ExpiresAt == nil || b.ExpiresAt.Sub(now) < 14*time.Minute || b.ExpiresAt.Sub(now) > 16*time.Minute {
		t.Fatalf("ban: %+v %v", b, err)
	}
	if again := s.Evaluate(ctx, now); len(again) != 0 {
		t.Fatalf("active ban re-created: %v", again)
	}
	// after the ban expires the same offender gets twice the duration
	later := now.Add(20 * time.Minute)
	attacks(tc, "203.0.113.5", 25, later)
	if got := s.Evaluate(ctx, later); len(got) != 1 {
		t.Fatalf("repeat offender not banned: %v", got)
	}
	b, _ = st.BanByIP(ctx, "203.0.113.5")
	if b.Offenses != 2 || b.ExpiresAt.Sub(later) < 29*time.Minute {
		t.Fatalf("escalation: %+v", b)
	}

	// an operator lifts the ban: the IP is not re-banned for detections from before
	b, _ = st.BanByIP(ctx, "203.0.113.5")
	liftedAt := later.UTC().Truncate(time.Second)
	if err := st.UpsertBan(ctx, &store.IPBan{IP: b.IP, Source: "auto", Offenses: 2, ExpiresAt: &liftedAt}); err != nil {
		t.Fatal(err)
	}
	if got := s.Evaluate(ctx, later.Add(time.Second)); len(got) != 0 {
		t.Fatalf("re-banned right after unban: %v", got)
	}
	_ = st.UpsertBan(ctx, &store.IPBan{IP: "203.0.113.5", Source: "auto", Offenses: 2, ExpiresAt: b.ExpiresAt})

	// push: the gateway receives the active list
	var body map[string]map[string]int64
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(200)
	}))
	defer gw.Close()
	s.PushURL = gw.URL
	if err := s.Push(ctx, later); err != nil {
		t.Fatal(err)
	}
	if exp, ok := body["ips"]["203.0.113.5"]; !ok || exp <= later.Unix() {
		t.Fatalf("push body %v", body)
	}

	// disabled → nothing new
	set.Enabled = false
	raw, _ = json.Marshal(set)
	_ = st.SetMeta(ctx, "autoban", string(raw))
	attacks(tc, "192.0.2.9", 40, later)
	if got := s.Evaluate(ctx, later); len(got) != 0 {
		t.Fatalf("banned while disabled: %v", got)
	}
}

// Security rules in Log mode are for trying a rule on real traffic: the visitors they match must
// not be banned (only Block matches and exploit/body detections count).
func TestLogRuleMatchesDoNotBan(t *testing.T) {
	s, tc, st := setup(t)
	ctx := context.Background()
	raw, _ := json.Marshal(DefaultSettings())
	_ = st.SetMeta(ctx, "autoban", string(raw))
	now := time.Now()
	for i := 0; i < 50; i++ {
		tc.Add(&traffic.Record{T: float64(now.Unix()) - float64(i), H: "shop.example.com", U: "/products", S: 200, IP: "203.0.113.9", R: "7:log"})
		tc.Add(&traffic.Record{T: float64(now.Unix()) - float64(i), H: "shop.example.com", U: "/wp-admin", S: 403, IP: "203.0.113.10", R: "8:block"})
	}
	got := s.Evaluate(ctx, now)
	if len(got) != 1 || got[0] != "203.0.113.10" {
		t.Fatalf("banned %v, want only the IP blocked by a rule", got)
	}
}

// Failed sign-ins on a login page are detections: guessing passwords gets the client
// banned like any other attack. Visitors only sent to the login page are not.
func TestFailedSignInsBan(t *testing.T) {
	s, tc, st := setup(t)
	ctx := context.Background()
	raw, _ := json.Marshal(DefaultSettings()) // 20 in 10 min
	_ = st.SetMeta(ctx, "autoban", string(raw))
	now := time.Now()
	for i := 0; i < 25; i++ {
		at := float64(now.Unix()) - float64(i)
		tc.Add(&traffic.Record{T: at, H: "photos.example.com", U: "/__corvus/login", M: "POST", S: 401, IP: "203.0.113.20", R: "login:failed"})
		tc.Add(&traffic.Record{T: at, H: "photos.example.com", U: "/", S: 302, IP: "203.0.113.21", R: "login:required"})
	}
	got := s.Evaluate(ctx, now)
	if len(got) != 1 || got[0] != "203.0.113.20" {
		t.Fatalf("banned %v, want only the client guessing passwords", got)
	}
	b, err := st.BanByIP(ctx, "203.0.113.20")
	if err != nil || b.Source != "auto" {
		t.Fatalf("ban: %+v %v", b, err)
	}
	found := false
	for _, k := range Kinds {
		found = found || k == "login_failed"
	}
	if !found {
		t.Errorf("login_failed not among the ban kinds: %v", Kinds)
	}
}

func TestBanUntil(t *testing.T) {
	now := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	set := DefaultSettings() // 15 min, doubling, max 7 days
	got := func(off int) time.Duration {
		u := banUntil(set, off, now)
		if u == nil {
			return -1
		}
		return u.Sub(now)
	}
	if got(1) != 15*time.Minute || got(2) != 30*time.Minute || got(5) != 4*time.Hour {
		t.Fatalf("escalation: %v %v %v", got(1), got(2), got(5))
	}
	if got(20) != 7*24*time.Hour {
		t.Fatalf("cap: %v", got(20))
	}
	set.MaxDurationS = 30 * 86400
	if got(20) != 30*24*time.Hour {
		t.Fatalf("30-day cap: %v", got(20))
	}
	set.PermanentAfter = 3
	if got(2) == -1 || got(3) != -1 || got(4) != -1 {
		t.Fatalf("permanent from offense 3: %v %v %v", got(2), got(3), got(4))
	}
}

func TestValidateDurations(t *testing.T) {
	s := DefaultSettings()
	s.MaxDurationS = 0
	if err := Validate(&s); err != nil || s.MaxDurationS != 7*86400 {
		t.Fatalf("default max: %v %d", err, s.MaxDurationS)
	}
	for _, bad := range []func(*Settings){
		func(s *Settings) { s.MaxDurationS = 31 * 86400 },
		func(s *Settings) { s.MaxDurationS = 60 }, // shorter than the first ban
		func(s *Settings) { s.PermanentAfter = 1 },
	} {
		s := DefaultSettings()
		bad(&s)
		if err := Validate(&s); err == nil {
			t.Fatalf("accepted invalid settings: %+v", s)
		}
	}
}

// The per-IP counts behind the checks keep one hour: longer windows are refused, and a
// longer window stored earlier is read as one hour.
func TestWindowAtMostOneHour(t *testing.T) {
	s := DefaultSettings()
	s.WindowS = 3600
	if err := Validate(&s); err != nil {
		t.Fatalf("one hour: %v", err)
	}
	s.WindowS = 3601
	if err := Validate(&s); err == nil {
		t.Fatal("window over an hour accepted")
	}
	_, _, st := setup(t)
	ctx := context.Background()
	stored := DefaultSettings()
	stored.WindowS = 86400
	raw, _ := json.Marshal(stored)
	_ = st.SetMeta(ctx, "autoban", string(raw))
	if got := Load(ctx, st).WindowS; got != 3600 {
		t.Fatalf("stored 24 h window loaded as %d s", got)
	}
}

// A scanner whose ban ended is banned again for the 4xx responses it gets after the
// ban, not only for security detections (which a path scanner has none of).
func TestScannerRebannedAfterBanEnds(t *testing.T) {
	s, tc, st := setup(t)
	ctx := context.Background()
	set := DefaultSettings()
	set.IncludeScans = true
	set.ScanThreshold = 20
	set.WindowS = 3600
	saveSettings(t, st, set)
	scan := func(at time.Time) {
		for i := 0; i < 30; i++ {
			tc.Add(&traffic.Record{T: float64(at.Unix() - int64(i)), H: "h", U: "/wp-login.php", S: 404, IP: "203.0.113.60"})
		}
	}
	now := time.Now().Truncate(time.Minute).Add(30 * time.Second)
	scan(now)
	if got := s.Evaluate(ctx, now); len(got) != 1 {
		t.Fatalf("first scanner ban: %v", got)
	}
	// an operator lifts the ban: the 4xx responses from before do not ban it again
	lifted := now.Add(90 * time.Second).UTC().Truncate(time.Second)
	if err := st.UpsertBan(ctx, &store.IPBan{IP: "203.0.113.60", Source: "auto", Offenses: 1, ExpiresAt: &lifted}); err != nil {
		t.Fatal(err)
	}
	if got := s.Evaluate(ctx, lifted.Add(time.Second)); len(got) != 0 {
		t.Fatalf("re-banned for scanning before the unban: %v", got)
	}
	// it goes straight back to scanning: banned again, for longer
	later := lifted.Add(time.Minute)
	scan(later)
	if got := s.Evaluate(ctx, later); len(got) != 1 {
		t.Fatalf("scanner not banned again after its ban ended: %v", got)
	}
	if b, _ := st.BanByIP(ctx, "203.0.113.60"); b.Offenses != 2 || !strings.HasPrefix(b.Reason, "possible scanner") {
		t.Fatalf("second ban: %+v", b)
	}
}

// Requests blocked by a host's fake-bot handling ("bot:block") count toward bans like
// block rules; fake claims that were only logged and verified bots do not.
func TestKindsIncludeBlockedBot(t *testing.T) {
	if !slices.Contains(Kinds, "blocked_bot") {
		t.Fatalf("Kinds = %v, want blocked_bot", Kinds)
	}
	s, tc, st := setup(t)
	ctx := context.Background()
	raw, _ := json.Marshal(DefaultSettings())
	_ = st.SetMeta(ctx, "autoban", string(raw))
	now := time.Now()
	for i := 0; i < 50; i++ {
		ts := float64(now.Unix()) - float64(i)
		tc.Add(&traffic.Record{T: ts, H: "shop.example.com", U: "/", S: 403, IP: "203.0.113.20", R: "bot:block", BOT: "f:googlebot"})
		tc.Add(&traffic.Record{T: ts, H: "shop.example.com", U: "/", S: 200, IP: "203.0.113.21", BOT: "f:googlebot"})
		tc.Add(&traffic.Record{T: ts, H: "shop.example.com", U: "/", S: 200, IP: "66.249.66.1", R: "ua:bot", BOT: "v:googlebot"})
	}
	got := s.Evaluate(ctx, now)
	if len(got) != 1 || got[0] != "203.0.113.20" {
		t.Fatalf("banned %v, want only the client blocked as a fake bot", got)
	}
}

// A scanner threshold above the limit, stored when there was none, is read as the limit, so
// the other settings can still be saved.
func TestScanThresholdStoredAboveLimit(t *testing.T) {
	_, _, st := setup(t)
	ctx := context.Background()
	s := DefaultSettings()
	s.ScanThreshold = 1000000000
	raw, _ := json.Marshal(s)
	_ = st.SetMeta(ctx, "autoban", string(raw))
	got := Load(ctx, st)
	if got.ScanThreshold != maxScanThreshold {
		t.Fatalf("scan threshold: %d", got.ScanThreshold)
	}
	if err := Validate(&got); err != nil {
		t.Fatalf("loaded settings refused: %v", err)
	}
}

// When ActiveBans fails (store unavailable / busy), Evaluate skips the round rather
// than treating already-banned IPs as unbanned and escalating their offenses.
func TestEvaluateSkipsWhenActiveBansFails(t *testing.T) {
	s, tc, st := setup(t)
	ctx := context.Background()
	now := time.Now()
	attacks(tc, "203.0.113.42", 25, now)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	if got := s.Evaluate(ctx, now); len(got) != 0 {
		t.Fatalf("banned %v, want none when ActiveBans fails", got)
	}
	if strings.Contains(buf.String(), "auto ban failed") {
		t.Fatalf("Evaluate proceeded past ActiveBans error and attempted UpsertBan: %s", buf.String())
	}
}
