package autoban

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"corvus/control/internal/store"
)

// captureLog redirects the default logger (all levels) for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

type fakeGateway struct {
	mu     sync.Mutex
	status int
	reply  string
	bodies []map[string]any
	epoch  string
}

func (g *fakeGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.URL.Path == "/bad-behaviour" {
		_, _ = io.WriteString(w, `{"hits":[],"epoch":"`+g.epoch+`"}`)
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	g.bodies = append(g.bodies, body)
	if g.status != 0 {
		w.WriteHeader(g.status)
	}
	_, _ = io.WriteString(w, g.reply)
}

func (g *fakeGateway) pushes() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.bodies)
}

func (g *fakeGateway) last() map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.bodies[len(g.bodies)-1]
}

func TestSyncSkipsUnchangedAndSendsChanges(t *testing.T) {
	s, _, st := setup(t)
	ctx := context.Background()
	g := &fakeGateway{epoch: "e1"}
	gw := httptest.NewServer(g)
	defer gw.Close()
	s.PushURL, s.HitsURL = gw.URL+"/bans", gw.URL+"/bad-behaviour"
	now := time.Now()
	ban := func(ip string) {
		if err := st.UpsertBan(ctx, &store.IPBan{IP: ip, Reason: "t", Source: "manual", Offenses: 1}); err != nil {
			t.Fatal(err)
		}
	}
	ban("203.0.113.1")
	ban("203.0.113.2")

	// first push: full list, the gateway sweeps its store (no "removed")
	if ok, err := s.sync(ctx, now, false); !ok || err != nil {
		t.Fatalf("first sync: %v %v", ok, err)
	}
	if _, has := g.last()["removed"]; has {
		t.Fatalf("first push must be a full sweep: %v", g.last())
	}
	// unchanged (also at a later "now"): nothing is sent
	if ok, err := s.sync(ctx, now.Add(15*time.Second), false); ok || err != nil || g.pushes() != 1 {
		t.Fatalf("unchanged list pushed: %v %v %d", ok, err, g.pushes())
	}
	// a lifted ban: pushed with the removed entry, no sweep
	if b, err := st.BanByIP(ctx, "203.0.113.2"); err != nil {
		t.Fatal(err)
	} else if _, err := st.LiftBan(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.sync(ctx, now.Add(30*time.Second), false); !ok || err != nil {
		t.Fatalf("changed list not pushed: %v %v", ok, err)
	}
	rem, _ := g.last()["removed"].([]any)
	ips, _ := g.last()["ips"].(map[string]any)
	if len(rem) != 1 || rem[0] != GatewayKey("203.0.113.2") || len(ips) != 1 {
		t.Fatalf("delta push: %v", g.last())
	}
	// Trigger (manual change) forces a push even when unchanged
	s.Trigger()
	if ok, _ := s.sync(ctx, now.Add(40*time.Second), false); !ok {
		t.Fatal("Trigger did not force a push")
	}
	if rem, ok := g.last()["removed"].([]any); !ok || len(rem) != 0 {
		t.Fatalf("forced push without changes: %v", g.last())
	}
	if ok, _ := s.sync(ctx, now.Add(50*time.Second), false); ok {
		t.Fatal("force not reset")
	}
	// after FullSyncEvery the list is pushed again with a full sweep
	if ok, _ := s.sync(ctx, now.Add(FullSyncEvery), false); !ok {
		t.Fatal("no push after FullSyncEvery")
	}
	if _, has := g.last()["removed"]; has {
		t.Fatalf("periodic push must sweep: %v", g.last())
	}
	n := g.pushes()

	// a restarted gateway (new epoch) gets the full list in the next round
	if _, err := s.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.sync(ctx, now.Add(FullSyncEvery+15*time.Second), false); ok {
		t.Fatal("same epoch must not force a push")
	}
	restarts := 0
	s.OnGatewayRestart = func() { restarts++ }
	g.mu.Lock()
	g.epoch = "e2"
	g.mu.Unlock()
	if _, err := s.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if restarts != 1 {
		t.Fatalf("OnGatewayRestart called %d times, want once", restarts)
	}
	if ok, _ := s.sync(ctx, now.Add(FullSyncEvery+30*time.Second), false); !ok || g.pushes() != n+1 {
		t.Fatal("new gateway epoch did not force a push")
	}
	if _, has := g.last()["removed"]; has {
		t.Fatalf("push after a gateway restart must sweep: %v", g.last())
	}
	if st := s.SyncStatus(); st.LastSuccess == nil || st.Entries != 1 || st.ConsecutiveFailures != 0 || st.Bytes == 0 {
		t.Fatalf("status: %+v", st)
	}
}

func TestSyncFailuresWarnAndRecover(t *testing.T) {
	s, _, _ := setup(t)
	ctx := context.Background()
	logs := captureLog(t)
	g := &fakeGateway{status: 503, reply: "no ban store\n"}
	gw := httptest.NewServer(g)
	defer gw.Close()
	s.PushURL = gw.URL + "/bans"
	now := time.Now()
	for i := 0; i < FailureWarnAfter-1; i++ {
		if _, err := s.sync(ctx, now, false); err == nil || !strings.Contains(err.Error(), "503: no ban store") {
			t.Fatalf("error = %v", err)
		}
	}
	if strings.Contains(logs.String(), "level=WARN") {
		t.Fatalf("warned too early:\n%s", logs)
	}
	// a failed push is retried every round (also when the list did not change)
	if ok, _ := s.sync(ctx, now, false); !ok {
		t.Fatal("failed push not retried")
	}
	if strings.Count(logs.String(), "level=WARN") != 1 || !strings.Contains(logs.String(), "no ban store") {
		t.Fatalf("no warning after %d failures:\n%s", FailureWarnAfter, logs)
	}
	_, _ = s.sync(ctx, now.Add(time.Minute), false)
	if strings.Count(logs.String(), "level=WARN") != 1 {
		t.Fatalf("warning repeated within the hour:\n%s", logs)
	}
	if st := s.SyncStatus(); st.ConsecutiveFailures != FailureWarnAfter+1 || st.LastSuccess != nil || !strings.Contains(st.LastError, "no ban store") {
		t.Fatalf("status: %+v", st)
	}
	_, _ = s.sync(ctx, now.Add(failureRewarn+time.Minute), false)
	if strings.Count(logs.String(), "level=WARN") != 2 {
		t.Fatalf("warning not repeated after an hour:\n%s", logs)
	}

	g.mu.Lock()
	g.status, g.reply = 0, "0\n"
	g.mu.Unlock()
	if _, err := s.sync(ctx, now.Add(2*time.Hour), false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "works again") {
		t.Fatalf("recovery not logged:\n%s", logs)
	}
	if st := s.SyncStatus(); st.ConsecutiveFailures != 0 || st.LastError != "" || st.LastSuccess == nil {
		t.Fatalf("status after recovery: %+v", st)
	}
	// the push after a failure is a full sweep (the gateway may hold part of it)
	if _, has := g.last()["removed"]; has {
		t.Fatalf("push after a failure must sweep: %v", g.last())
	}
}

func TestSyncTooLarge(t *testing.T) {
	s := &Service{PushURL: "http://127.0.0.1:1/bans"}
	err := s.send(context.Background(), make([]byte, MaxPushBytes+1), 400000)
	if err == nil || !strings.Contains(err.Error(), "too large") || !strings.Contains(err.Error(), "400000 bans") {
		t.Fatalf("err = %v", err)
	}
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = io.WriteString(w, "<html>413 Request Entity Too Large</html>")
	}))
	defer gw.Close()
	s.PushURL = gw.URL
	if err := s.send(context.Background(), []byte(`{"ips":{}}`), 0); err == nil || !strings.Contains(err.Error(), "body limit") {
		t.Fatalf("413: %v", err)
	}
	gw2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "<html>bad</html>")
	}))
	defer gw2.Close()
	s.PushURL = gw2.URL
	if err := s.send(context.Background(), []byte(`{}`), 0); err == nil || err.Error() != "gateway answered 502" {
		t.Fatalf("html error page: %v", err)
	}
	var tr PushTracker
	tr.Record(time.Now(), 1, 1, errors.New("x"))
	if tr.Status().ConsecutiveFailures != 1 {
		t.Fatal("tracker")
	}
}

// The gateway's ban store must hold every ban corvus-control pushes: a longer list makes
// it push out entries at random (16m held about 130,000 while pushes allowed 300,000).
func TestGatewayBanCapacity(t *testing.T) {
	raw, err := os.ReadFile("../compiler/templates/nginx.conf.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	conf := string(raw)
	m := regexp.MustCompile(`lua_shared_dict corvus_bans (\d+)m;`).FindStringSubmatch(conf)
	if m == nil {
		t.Fatal("corvus_bans not found")
	}
	mb, _ := strconv.Atoi(m[1])
	// measured with OpenResty: about 130 bytes per entry (16m: 130,239 entries)
	if capacity := mb << 20 / 130; capacity < MaxBanEntries*5/4 {
		t.Fatalf("corvus_bans %dm holds about %d bans, need %d plus room for local bans", mb, capacity, MaxBanEntries)
	}
	if !regexp.MustCompile(`lua_shared_dict corvus_ctl \d+m;`).MatchString(conf) {
		t.Fatal("corvus_ctl (control keys apart from client records) missing")
	}
	m = regexp.MustCompile(`location = /bans \{[^}]*client_max_body_size (\d+)m;[^}]*client_body_buffer_size (\d+)m;`).FindStringSubmatch(conf)
	if m == nil || m[1] != strconv.Itoa(MaxPushBytes>>20) || m[2] != m[1] {
		t.Fatalf("/bans body limits %v, want %dm", m, MaxPushBytes>>20)
	}
	// the longest entries (IPv6 /64 with an expiry) fit MaxPushBytes
	p := banPayload{IPs: map[string]int64{}}
	for i := 0; i < MaxBanEntries; i++ {
		p.IPs[fmt.Sprintf("2001:%04x:%04x:ffff", i>>16, i&0xffff)] = 1999999999
	}
	if b, _ := json.Marshal(p); len(b) > MaxPushBytes {
		t.Fatalf("%d bans take %d bytes, more than %d", MaxBanEntries, len(b), MaxPushBytes)
	}
}

// Over MaxBanEntries, manual bans and then the newest bans are pushed; the rest are
// reported in the sync status.
func TestCapBans(t *testing.T) {
	list := []store.IPBan{ // newest first, as Store.ActiveBans returns them
		{IP: "a", Source: "auto"}, {IP: "b", Source: "auto"}, {IP: "m", Source: "manual"}, {IP: "c", Source: "auto"},
	}
	got, omitted := capBans(list, 2)
	if len(got) != 2 || got[0].IP != "m" || got[1].IP != "a" || omitted != 2 {
		t.Fatalf("capBans = %v, %d", got, omitted)
	}
	if got, omitted := capBans(list, 4); len(got) != 4 || omitted != 0 {
		t.Fatalf("under the limit: %v, %d", got, omitted)
	}
}

func TestSyncCapsBanList(t *testing.T) {
	s, _, st := setup(t)
	ctx := context.Background()
	logs := captureLog(t)
	old := MaxBanEntries
	MaxBanEntries = 2
	defer func() { MaxBanEntries = old }()
	g := &fakeGateway{}
	gw := httptest.NewServer(g)
	defer gw.Close()
	s.PushURL = gw.URL + "/bans"
	now := time.Now()
	exp := now.Add(time.Hour)
	for _, b := range []store.IPBan{
		{IP: "192.0.2.1", Source: "auto"},
		{IP: "192.0.2.2", Source: "manual"},
		{IP: "192.0.2.3", Source: "auto"},
		{IP: "192.0.2.4", Source: "auto"},
	} {
		b.Reason, b.Offenses, b.ExpiresAt = "t", 1, &exp
		if err := st.UpsertBan(ctx, &b); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.sync(ctx, now, true); err != nil {
		t.Fatal(err)
	}
	ips, _ := g.last()["ips"].(map[string]any)
	if _, ok := ips["192.0.2.2"]; !ok || len(ips) != 2 {
		t.Fatalf("pushed %v, want 2 bans with the manual one", ips)
	}
	if ss := s.SyncStatus(); ss.Omitted != 2 || ss.Entries != 2 {
		t.Fatalf("status: %+v", ss)
	}
	if !strings.Contains(logs.String(), "omitted=2") {
		t.Fatalf("no warning:\n%s", logs)
	}
	MaxBanEntries = 10
	if _, err := s.sync(ctx, now, true); err != nil {
		t.Fatal(err)
	}
	if ss := s.SyncStatus(); ss.Omitted != 0 || ss.Entries != 4 {
		t.Fatalf("status under the limit: %+v", ss)
	}
}

// After a push that changed the list, the seed file holds it for a restarting gateway
// (rules.lua seed_bans); unchanged pushes leave the file alone.
func TestSyncWritesSeedFile(t *testing.T) {
	s, _, st := setup(t)
	ctx := context.Background()
	g := &fakeGateway{}
	gw := httptest.NewServer(g)
	defer gw.Close()
	s.PushURL = gw.URL + "/bans"
	s.SeedFile = filepath.Join(t.TempDir(), "bans-seed.json")
	now := time.Now()
	if err := st.UpsertBan(ctx, &store.IPBan{IP: "2001:db8:1:2::/64", Reason: "t", Source: "auto", Offenses: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.sync(ctx, now, true); err != nil {
		t.Fatal(err)
	}
	var seed struct {
		IPs     map[string]int64 `json:"ips"`
		Written int64            `json:"written"`
	}
	raw, err := os.ReadFile(s.SeedFile)
	if err != nil || json.Unmarshal(raw, &seed) != nil {
		t.Fatalf("seed file: %v %s", err, raw)
	}
	if v, ok := seed.IPs["2001:0db8:0001:0002"]; !ok || v != 0 || seed.Written != now.Unix() || len(seed.IPs) != 1 {
		t.Fatalf("seed: %+v", seed)
	}
	// unchanged list: not rewritten
	_ = os.Remove(s.SeedFile)
	if _, err := s.sync(ctx, now.Add(time.Second), true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.SeedFile); !os.IsNotExist(err) {
		t.Fatalf("unchanged list rewritten: %v", err)
	}
	// a failed push does not write it
	if err := st.UpsertBan(ctx, &store.IPBan{IP: "192.0.2.9", Reason: "t", Source: "manual", Offenses: 1}); err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	g.status = 503
	g.mu.Unlock()
	_, _ = s.sync(ctx, now.Add(2*time.Second), true)
	if _, err := os.Stat(s.SeedFile); !os.IsNotExist(err) {
		t.Fatalf("written after a failed push: %v", err)
	}
}
