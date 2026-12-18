package underattack

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"corvus/control/internal/autoban"
	"corvus/control/internal/store"
	"corvus/control/internal/traffic"
)

// fakeTraffic returns fixed per-host samples (requests, blocked over the window), without
// client counts.
type fakeTraffic map[string][2]int64

func (f fakeTraffic) TrackClients([]string) {}

func (f fakeTraffic) Sample(host string, d time.Duration, now time.Time) traffic.Sample {
	s := f[host]
	return traffic.Sample{Requests: s[0], Counted: s[0], Blocked: s[1], Secs: int64(d.Seconds())}
}

// sampleTraffic returns fixed per-host samples (Secs = the window) and records the
// tracked hosts.
type sampleTraffic struct {
	m       map[string]traffic.Sample
	tracked []string
}

func (f *sampleTraffic) TrackClients(h []string) { f.tracked = h }

func (f *sampleTraffic) Sample(host string, d time.Duration, now time.Time) traffic.Sample {
	s := f.m[host]
	s.Secs = int64(d.Seconds())
	return s
}

func openStore(t *testing.T, path string) *store.Store {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func addHost(t *testing.T, st *store.Store, domain, mode string, cfg store.UnderAttackConfig) *store.ProxyHost {
	t.Helper()
	h := &store.ProxyHost{Domains: []string{domain}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, WaitroomPath: "/",
		ClientIP: "direct", BodyInspection: "log", BodyMaxKB: 1024, Enabled: true, UnderAttack: mode, UnderAttackConfig: cfg}
	if err := st.SaveProxyHost(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAutoActivationHysteresis(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "corvus.db")
	st := openStore(t, path)
	h := addHost(t, st, "shop.example.com", "auto", store.UnderAttackConfig{}) // defaults: 200 r/s over 30 s, 50 %, 15 min
	addHost(t, st, "manual.example.com", "on", store.UnderAttackConfig{})
	addHost(t, st, "off.example.com", "off", store.UnderAttackConfig{})
	tr := fakeTraffic{"shop.example.com": {3000, 0}, "manual.example.com": {90000, 0}, "off.example.com": {90000, 0}} // 100 r/s
	s := &Service{Store: st, Traffic: tr}
	t0 := time.Unix(1_800_000_000, 0)

	if got := s.Evaluate(ctx, t0); len(got) != 0 {
		t.Fatalf("below threshold: %+v", got)
	}
	tr["shop.example.com"] = [2]int64{9000, 0} // 300 r/s
	got := s.Evaluate(ctx, t0.Add(10*time.Second))
	if len(got) != 1 || !got[0].On || got[0].HostID != h.ID || got[0].Host != "shop.example.com" {
		t.Fatalf("activation: %+v", got)
	}
	if got := s.Evaluate(ctx, t0.Add(20*time.Second)); len(got) != 0 {
		t.Fatalf("still over: no new transition, got %+v", got)
	}
	// still over the threshold at +10 min: the period is extended from there
	if got := s.Evaluate(ctx, t0.Add(10*time.Minute)); len(got) != 0 {
		t.Fatal(got)
	}
	tr["shop.example.com"] = [2]int64{300, 0}
	// 15 min after the activation, but only 14 min after the last hot round: still active
	if got := s.Evaluate(ctx, t0.Add(15*time.Minute+10*time.Second)); len(got) != 0 {
		t.Fatalf("hysteresis: deactivated too early: %+v", got)
	}
	sts, _ := s.Statuses(ctx, t0.Add(15*time.Minute+10*time.Second))
	if len(sts) != 2 || !sts[0].Active || sts[0].Mode != "auto" || sts[0].Until == nil || !sts[1].Active || sts[1].Mode != "on" {
		t.Fatalf("statuses: %+v", sts)
	}
	got = s.Evaluate(ctx, t0.Add(25*time.Minute))
	if len(got) != 1 || got[0].On || got[0].Manual {
		t.Fatalf("deactivation: %+v", got)
	}
	if d := s.Drain(); len(d) != 2 || !d[0].On || d[1].On {
		t.Fatalf("drain: %+v", d)
	}
	if d := s.Drain(); len(d) != 0 {
		t.Fatalf("drained twice: %+v", d)
	}
}

func TestBlockedRatio(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "corvus.db"))
	zero := 0.0
	addHost(t, st, "a.example.com", "auto", store.UnderAttackConfig{})
	addHost(t, st, "b.example.com", "auto", store.UnderAttackConfig{BlockedPct: &zero})
	addHost(t, st, "c.example.com", "auto", store.UnderAttackConfig{})
	addHost(t, st, "d.example.com", "auto", store.UnderAttackConfig{})
	addHost(t, st, "e.example.com", "auto", store.UnderAttackConfig{})
	addHost(t, st, "f.example.com", "auto", store.UnderAttackConfig{})
	tr := &sampleTraffic{m: map[string]traffic.Sample{
		// 20 r/s, 25 of 40 clients blocked
		"a.example.com": {Requests: 600, Counted: 600, Blocked: 400, Clients: 40, BlockedClients: 25, Tracked: true},
		"b.example.com": {Requests: 600, Counted: 600, Blocked: 400, Clients: 40, BlockedClients: 25, Tracked: true}, // ratio disabled
		"c.example.com": {Requests: 40, Counted: 40, Blocked: 40, Clients: 30, BlockedClients: 30, Tracked: true},    // too few requests to judge
		// one client sends 60 exploit probes to a quiet host: one blocked client
		"d.example.com": {Requests: 70, Counted: 70, Blocked: 60, Clients: 4, BlockedClients: 1, Tracked: true},
		// enough blocked clients, but no more traffic than usual (normal 500 per window)
		"e.example.com": {Requests: 600, Counted: 600, Blocked: 300, Clients: 40, BlockedClients: 25, Tracked: true, Normal: 500},
		// client counts not known yet (just started)
		"f.example.com": {Requests: 600, Counted: 600, Blocked: 400},
	}}
	s := &Service{Store: st, Traffic: tr}
	got := s.Evaluate(ctx, time.Unix(1_800_000_000, 0))
	if len(got) != 1 || got[0].Host != "a.example.com" {
		t.Fatalf("ratio: %+v", got)
	}
	if len(tr.tracked) != 6 {
		t.Fatalf("tracked hosts: %v", tr.tracked)
	}
}

// Blocked requests of a few clients cannot switch the mode on, however many they send:
// each client weighs one. Regression: 60 exploit probes from one or a few addresses to a
// quiet host turned it on for 15 minutes.
func TestBlockedRatioPerClient(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "corvus.db"))
	addHost(t, st, "quiet.example.com", "auto", store.UnderAttackConfig{})
	tc := traffic.New()
	s := &Service{Store: st, Traffic: tc}
	now := time.Now().Truncate(10 * time.Second)
	s.Evaluate(ctx, now) // starts counting the host's clients
	ts := float64(now.Add(-15 * time.Second).Unix())
	for i := 0; i < 10; i++ {
		tc.Add(&traffic.Record{T: ts, H: "quiet.example.com", U: "/", S: 200, IP: "198.51.100.1"})
	}
	for i := 0; i < 120; i++ { // 12 addresses, 10 probes each
		tc.Add(&traffic.Record{T: ts, H: "quiet.example.com", U: "/.env", S: 403, X: "dotfile", IP: "203.0.113." + strconv.Itoa(i%12)})
	}
	if got := s.Evaluate(ctx, now.Add(5*time.Second)); len(got) != 0 {
		t.Fatalf("a dozen clients switched the mode on: %+v", got)
	}
	for i := 0; i < 30; i++ { // many distinct clients blocked: an attack
		tc.Add(&traffic.Record{T: ts, H: "quiet.example.com", U: "/.env", S: 403, X: "dotfile", IP: "192.0.2." + strconv.Itoa(i)})
	}
	if got := s.Evaluate(ctx, now.Add(6*time.Second)); len(got) != 1 || !got[0].On {
		t.Fatalf("many blocked clients: %+v", got)
	}
}

// While the mode is on, requests of clients without a pass (BN "c": challenged, or
// refused before the challenge) do not keep it on; the volume is not compared with the
// normal traffic either (the attack raised it).
func TestActiveModeIgnoresUnverified(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "corvus.db"))
	addHost(t, st, "shop.example.com", "auto", store.UnderAttackConfig{})
	tr := &sampleTraffic{m: map[string]traffic.Sample{
		"shop.example.com": {Requests: 900, Counted: 900, Blocked: 600, Clients: 60, BlockedClients: 40, Tracked: true},
	}}
	s := &Service{Store: st, Traffic: tr}
	t0 := time.Unix(1_800_000_000, 0)
	if got := s.Evaluate(ctx, t0); len(got) != 1 || !got[0].On {
		t.Fatalf("activation: %+v", got)
	}
	// still an attack among clients with a pass, normal volume now high: extended
	tr.m["shop.example.com"] = traffic.Sample{Requests: 900, Counted: 900, Blocked: 600, Clients: 60, BlockedClients: 40, Tracked: true, Normal: 900}
	s.Evaluate(ctx, t0.Add(10*time.Minute))
	// only unverified clients still send blocked requests: nothing counted, not extended
	tr.m["shop.example.com"] = traffic.Sample{Requests: 900, Counted: 30, Blocked: 0, Clients: 5, BlockedClients: 0, Tracked: true}
	if got := s.Evaluate(ctx, t0.Add(24*time.Minute)); len(got) != 0 {
		t.Fatalf("ended too early: %+v", got)
	}
	if got := s.Evaluate(ctx, t0.Add(25*time.Minute)); len(got) != 1 || got[0].On {
		t.Fatalf("not ended 15 minutes after the last hot round: %+v", got)
	}
}

func TestPersistenceAndManualDeactivation(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "corvus.db")
	st := openStore(t, path)
	h := addHost(t, st, "shop.example.com", "auto", store.UnderAttackConfig{RPS: 10, DurationS: 600})
	tr := fakeTraffic{"shop.example.com": {3000, 0}}
	t0 := time.Unix(1_800_000_000, 0)
	if got := (&Service{Store: st, Traffic: tr}).Evaluate(ctx, t0); len(got) != 1 {
		t.Fatal(got)
	}

	// a restarted control plane (new service, same store) knows the activation
	s := &Service{Store: st, Traffic: fakeTraffic{}}
	sts, err := s.Statuses(ctx, t0.Add(time.Minute))
	if err != nil || len(sts) != 1 || !sts[0].Active || !sts[0].Until.Equal(t0.Add(10*time.Minute)) {
		t.Fatalf("after restart: %+v %v", sts, err)
	}
	if got := s.Evaluate(ctx, t0.Add(time.Minute)); len(got) != 0 {
		t.Fatalf("after restart: re-activated or ended: %+v", got)
	}

	// manual deactivation, then no automatic re-activation for one period
	s.Traffic = tr
	if err := s.Deactivate(ctx, h.ID, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.Deactivate(ctx, h.ID, t0.Add(2*time.Minute)); err != ErrNotActive {
		t.Fatalf("second deactivate: %v", err)
	}
	if d := s.Drain(); len(d) != 1 || d[0].On || !d[0].Manual {
		t.Fatalf("manual transition: %+v", d)
	}
	if got := s.Evaluate(ctx, t0.Add(5*time.Minute)); len(got) != 0 {
		t.Fatalf("re-activated during hold: %+v", got)
	}
	if got := s.Evaluate(ctx, t0.Add(13*time.Minute)); len(got) != 1 || !got[0].On {
		t.Fatalf("after hold: %+v", got)
	}

	// switching the host away from auto ends the activation silently
	h.UnderAttack = "off"
	if err := st.SaveProxyHost(ctx, h); err != nil {
		t.Fatal(err)
	}
	if got := s.Evaluate(ctx, t0.Add(14*time.Minute)); len(got) != 0 {
		t.Fatal(got)
	}
	if p := s.Payload(ctx, t0.Add(14*time.Minute)); len(p.Hosts) != 0 {
		t.Fatalf("payload after mode off: %+v", p)
	}
}

func TestPush(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "corvus.db"))
	if err := st.SetMeta(ctx, "autoban", `{"enabled":false,"exempt":["10.1.0.0/16"]}`); err != nil {
		t.Fatal(err)
	}
	h := addHost(t, st, "shop.example.com", "auto", store.UnderAttackConfig{})
	var body []byte
	var method string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		body, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte("1\n"))
	}))
	defer gw.Close()
	s := &Service{Store: st, Traffic: fakeTraffic{"shop.example.com": {9000, 0}}, PushURL: gw.URL}
	t0 := time.Unix(1_800_000_000, 0)
	s.Evaluate(ctx, t0)
	if err := s.Push(ctx, t0); err != nil {
		t.Fatal(err)
	}
	var p struct {
		Hosts  map[string]int64 `json:"hosts"`
		Exempt []string         `json:"exempt"`
		Now    int64            `json:"now"`
	}
	if err := json.Unmarshal(body, &p); err != nil || method != http.MethodPut {
		t.Fatalf("%s %s %v", method, body, err)
	}
	want := t0.Add(15 * time.Minute).Unix()
	if p.Hosts[strconv.FormatInt(h.ID, 10)] != want || len(p.Hosts) != 1 || p.Now != t0.Unix() {
		t.Fatalf("hosts: %s", body)
	}
	if len(p.Exempt) != 3 || p.Exempt[0] != "7f000000/8" || p.Exempt[2] != "0a010000/16" {
		t.Fatalf("exempt: %v", p.Exempt)
	}
	// after the period the host is no longer pushed (the gateway entry also expires)
	if p := s.Payload(ctx, t0.Add(16*time.Minute)); len(p.Hosts) != 0 {
		t.Fatalf("expired activation pushed: %+v", p)
	}
}

func TestSyncSkipsUnchanged(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "corvus.db"))
	addHost(t, st, "shop.example.com", "auto", store.UnderAttackConfig{})
	pushes, status := 0, 200
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pushes++
		w.WriteHeader(status)
		_, _ = w.Write([]byte("no under-attack store\n"))
	}))
	defer gw.Close()
	s := &Service{Store: st, Traffic: fakeTraffic{}, PushURL: gw.URL}
	t0 := time.Unix(1_800_000_000, 0)
	if ok, err := s.sync(ctx, t0, false); !ok || err != nil || pushes != 1 {
		t.Fatalf("first sync: %v %v %d", ok, err, pushes)
	}
	// unchanged: not pushed again until maxPushAge
	if ok, _ := s.sync(ctx, t0.Add(10*time.Second), false); ok || pushes != 1 {
		t.Fatal("unchanged set pushed")
	}
	if ok, _ := s.sync(ctx, t0.Add(maxPushAge), false); !ok || pushes != 2 {
		t.Fatal("not pushed after maxPushAge")
	}
	s.Trigger()
	if ok, _ := s.sync(ctx, t0.Add(maxPushAge+time.Second), false); !ok || pushes != 3 {
		t.Fatal("Trigger did not force a push")
	}
	// a failed push is retried every round and reported
	status = 503
	s.Trigger()
	for i := 0; i < 2; i++ {
		if _, err := s.sync(ctx, t0.Add(maxPushAge+2*time.Second), false); err == nil || err.Error() != "gateway answered 503: no under-attack store" {
			t.Fatalf("err = %v", err)
		}
	}
	if st := s.SyncStatus(); st.ConsecutiveFailures != 2 || st.LastSuccess == nil {
		t.Fatalf("status: %+v", st)
	}
}

// A gateway restart noticed by the automatic bans (new shared-memory epoch) makes the
// next round push the unchanged set at once instead of after maxPushAge.
func TestGatewayRestartForcesPush(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "corvus.db"))
	addHost(t, st, "shop.example.com", "auto", store.UnderAttackConfig{})
	pushes, epoch := 0, "e1"
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(autoban.StatusKeyHeader) != "k" { // the gateway's per-start key
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"hits":[],"epoch":"` + epoch + `"}`))
			return
		}
		pushes++
	}))
	defer gw.Close()
	s := &Service{Store: st, Traffic: fakeTraffic{}, PushURL: gw.URL + "/under-attack", StatusKey: "k"}
	ban := &autoban.Service{Store: st, HitsURL: gw.URL + "/bad-behaviour", StatusKey: "k", OnGatewayRestart: s.Trigger}
	t0 := time.Unix(1_800_000_000, 0)
	if _, err := ban.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.sync(ctx, t0, false); !ok || err != nil || pushes != 1 {
		t.Fatalf("first sync: %v %v %d", ok, err, pushes)
	}
	if _, err := ban.Pull(ctx); err != nil { // same epoch
		t.Fatal(err)
	}
	if ok, _ := s.sync(ctx, t0.Add(10*time.Second), false); ok {
		t.Fatal("unchanged set pushed without a gateway restart")
	}
	epoch = "e2" // the gateway restarted with empty shared memory
	if _, err := ban.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.sync(ctx, t0.Add(20*time.Second), false); !ok || pushes != 2 {
		t.Fatalf("gateway restart did not force a push (%d pushes)", pushes)
	}
}
