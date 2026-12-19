package autoban

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"corvus/control/internal/ipset"
	"corvus/control/internal/store"
)

// loadSnapshot reads the file the current link names (and checks its name is its hash).
func loadSnapshot(t *testing.T, dir string) (*ipset.Set, string) {
	t.Helper()
	name := SnapshotCurrent(dir)
	if name == "" {
		t.Fatal("no current link")
	}
	d := &ipset.Dir{Path: dir}
	set, err := d.Load(name[:len(name)-len(".bin")])
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return set, name
}

func has(set *ipset.Set, addr string) bool {
	ok, _ := set.Contains(netip.MustParseAddr(addr))
	return ok
}

func ban(t *testing.T, st *store.Store, ip, source string, exp *time.Time) *store.IPBan {
	t.Helper()
	b := &store.IPBan{IP: ip, Reason: "test", Source: source, Offenses: 1, ExpiresAt: exp}
	if err := st.UpsertBan(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	got, err := st.BanByIP(context.Background(), ip)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func snapSetup(t *testing.T) (*Service, *store.Store, string) {
	s, _, st := setup(t)
	s.SnapshotDir = filepath.Join(t.TempDir(), "bans")
	return s, st, s.SnapshotDir
}

// The stream file holds exactly what the push holds: single addresses exactly, IPv6
// /64 bans as the whole /64.
func TestSnapshotMatchesPushedBans(t *testing.T) {
	s, st, dir := snapSetup(t)
	ctx := context.Background()
	ban(t, st, "192.0.2.7", "manual", nil)
	ban(t, st, "2001:db8::5", "manual", nil)
	exp := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	ban(t, st, "2001:db8:1:2::/64", "auto", &exp)
	ban(t, st, "2001:db8:9:9::/64", "manual", nil)
	if _, err := s.sync(ctx, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	set, _ := loadSnapshot(t, dir)
	for addr, want := range map[string]bool{
		"192.0.2.7": true, "192.0.2.8": false, "192.0.2.6": false,
		"2001:db8::5": true, "2001:db8::6": false,
		"2001:db8:1:2::": true, "2001:db8:1:2:ffff:ffff:ffff:ffff": true, "2001:db8:1:2:1234::9": true,
		"2001:db8:1:3::": false, "2001:db8:1:1:ffff:ffff:ffff:ffff": false,
		"2001:db8:9:9::1": true, "2001:db8:9:a::1": false,
	} {
		if got := has(set, addr); got != want {
			t.Errorf("%s: %v, want %v", addr, got, want)
		}
	}
	if set.Ranges() != 4 {
		t.Fatalf("ranges %d", set.Ranges())
	}
}

// Only a change of the banned keys rewrites the file: an extended expiry does not.
func TestSnapshotUnchangedNoRewrite(t *testing.T) {
	s, st, dir := snapSetup(t)
	ctx := context.Background()
	exp := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	b := ban(t, st, "198.51.100.4", "auto", &exp)
	now := time.Now()
	if err := s.WriteSnapshot(ctx, now); err != nil {
		t.Fatal(err)
	}
	_, name := loadSnapshot(t, dir)
	fi1, _ := os.Lstat(filepath.Join(dir, name))
	li1, _ := os.Lstat(filepath.Join(dir, SnapshotLink))
	later := exp.Add(time.Hour)
	b.ExpiresAt = &later
	if err := st.UpsertBan(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.sync(ctx, now.Add(time.Minute), false); err != nil {
		t.Fatal(err)
	}
	_, name2 := loadSnapshot(t, dir)
	fi2, _ := os.Lstat(filepath.Join(dir, name2))
	li2, _ := os.Lstat(filepath.Join(dir, SnapshotLink))
	if name2 != name || !fi1.ModTime().Equal(fi2.ModTime()) || !li1.ModTime().Equal(li2.ModTime()) {
		t.Fatalf("rewritten: %s %v → %s %v", name, fi1.ModTime(), name2, fi2.ModTime())
	}
}

func TestSnapshotLiftRewrites(t *testing.T) {
	s, st, dir := snapSetup(t)
	ctx := context.Background()
	b := ban(t, st, "192.0.2.7", "manual", nil)
	ban(t, st, "192.0.2.9", "manual", nil)
	now := time.Now()
	if err := s.WriteSnapshot(ctx, now); err != nil {
		t.Fatal(err)
	}
	set, name := loadSnapshot(t, dir)
	if !has(set, "192.0.2.7") {
		t.Fatal("not banned")
	}
	if _, err := st.LiftBan(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.sync(ctx, now.Add(10*time.Second), false); err != nil {
		t.Fatal(err)
	}
	set, name2 := loadSnapshot(t, dir)
	if name2 == name || has(set, "192.0.2.7") || !has(set, "192.0.2.9") {
		t.Fatalf("lift not written: %s → %s", name, name2)
	}
	// the previous file stays for workers that read the link just before it changed
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		t.Fatal("previous file removed at once")
	}
}

// A second change within SnapshotMinInterval waits for the interval to end; Run writes
// it then (trailing write) instead of at the next round.
func TestSnapshotCoalesce5s(t *testing.T) {
	s, st, dir := snapSetup(t)
	ctx := context.Background()
	t0 := time.Now()
	ban(t, st, "192.0.2.1", "manual", nil)
	if err := s.writeSnapshotNow(ctx, t0, false); err != nil {
		t.Fatal(err)
	}
	ban(t, st, "192.0.2.2", "manual", nil)
	if err := s.writeSnapshotNow(ctx, t0.Add(2*time.Second), false); err != nil {
		t.Fatal(err)
	}
	if at := s.snapshotRetry(); !at.Equal(t0.Add(SnapshotMinInterval)) {
		t.Fatalf("retry at %v, want %v", at, t0.Add(SnapshotMinInterval))
	}
	set, _ := loadSnapshot(t, dir)
	if has(set, "192.0.2.2") {
		t.Fatal("written within the interval")
	}
	if err := s.writeSnapshotNow(ctx, t0.Add(SnapshotMinInterval), false); err != nil {
		t.Fatal(err)
	}
	set, _ = loadSnapshot(t, dir)
	if !has(set, "192.0.2.2") || !s.snapshotRetry().IsZero() {
		t.Fatal("trailing write missing")
	}

	// through Run: a manual ban right after a write reaches the file within the interval
	// plus a little, without waiting for the 15-second round
	s2, st2, dir2 := snapSetup(t)
	ban(t, st2, "203.0.113.1", "manual", nil)
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s2.Run(rctx)
	waitFor(t, 3*time.Second, func() bool { return SnapshotCurrent(dir2) != "" })
	ban(t, st2, "203.0.113.2", "manual", nil)
	start := time.Now()
	s2.Trigger()
	waitFor(t, SnapshotMinInterval+3*time.Second, func() bool {
		set, err := (&ipset.Dir{Path: dir2}).Load(trimBin(SnapshotCurrent(dir2)))
		return err == nil && has(set, "203.0.113.2")
	})
	if d := time.Since(start); d > SnapshotMinInterval+2*time.Second {
		t.Fatalf("trailing write took %v", d)
	}
}

func trimBin(name string) string {
	if len(name) > 4 {
		return name[:len(name)-4]
	}
	return name
}

func waitFor(t *testing.T, d time.Duration, f func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", d)
}

// Streams are protected even when the gateway's status port refuses the push.
func TestSnapshotWrittenWhenPushFails(t *testing.T) {
	s, st, dir := snapSetup(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer srv.Close()
	s.PushURL = srv.URL
	ban(t, st, "192.0.2.50", "manual", nil)
	if _, err := s.sync(context.Background(), time.Now(), false); err == nil {
		t.Fatal("push did not fail")
	}
	set, _ := loadSnapshot(t, dir)
	if !has(set, "192.0.2.50") {
		t.Fatal("ban missing from the stream file")
	}
}

func TestSnapshotNoPushURL(t *testing.T) {
	s, st, dir := snapSetup(t)
	ban(t, st, "192.0.2.51", "manual", nil)
	pushed, err := s.sync(context.Background(), time.Now(), false)
	if err != nil || pushed {
		t.Fatalf("pushed %v %v", pushed, err)
	}
	set, _ := loadSnapshot(t, dir)
	if !has(set, "192.0.2.51") {
		t.Fatal("ban missing")
	}
	// neither push nor snapshot: nothing to do
	s2, _, _ := setup(t)
	if pushed, err := s2.sync(context.Background(), time.Now(), false); err != nil || pushed {
		t.Fatalf("no target: %v %v", pushed, err)
	}
	if err := s2.WriteSnapshot(context.Background(), time.Now()); err == nil {
		t.Fatal("WriteSnapshot without a directory")
	}
}

// Old files are removed, except the current one, the previous one and recent ones.
func TestSnapshotGC(t *testing.T) {
	s, st, dir := snapSetup(t)
	ctx := context.Background()
	now := time.Now()
	var names []string
	for i := 1; i <= 4; i++ {
		ban(t, st, fmt.Sprintf("192.0.2.%d", i), "manual", nil)
		if err := s.writeSnapshotNow(ctx, now.Add(time.Duration(i)*10*time.Second), false); err != nil {
			t.Fatal(err)
		}
		names = append(names, SnapshotCurrent(dir))
	}
	// age the first three files
	old := now.Add(-time.Hour)
	for _, n := range names[:3] {
		if err := os.Chtimes(filepath.Join(dir, n), old, old); err != nil {
			t.Fatal(err)
		}
	}
	junk := filepath.Join(dir, "not-a-list.txt")
	if err := os.WriteFile(junk, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ban(t, st, "192.0.2.5", "manual", nil)
	if err := s.writeSnapshotNow(ctx, now.Add(time.Minute), false); err != nil {
		t.Fatal(err)
	}
	cur := SnapshotCurrent(dir)
	for i, n := range names {
		_, err := os.Stat(filepath.Join(dir, n))
		keep := i == 3 // the previous one (the others are old)
		if keep != (err == nil) {
			t.Errorf("file %d (%s): kept=%v", i, n, err == nil)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, cur)); err != nil {
		t.Fatal("current removed")
	}
	if _, err := os.Stat(junk); err != nil {
		t.Fatal("other file removed")
	}
}

// Over MaxBanEntries the file leaves out the same bans as the push (manual first).
func TestSnapshotCapsLikePush(t *testing.T) {
	n := MaxBanEntries + 1
	list := make([]store.IPBan, 0, n)
	for i := 0; i < n; i++ { // newest first, all automatic, the last (oldest) left out
		list = append(list, store.IPBan{IP: fmt.Sprintf("10.%d.%d.%d", i>>16&255, i>>8&255, i&255), Source: "auto"})
	}
	list[n-1].Source = "manual" // the oldest is manual: kept, the oldest automatic is left out
	capped, omitted := capBans(list, MaxBanEntries)
	if omitted != 1 {
		t.Fatalf("omitted %d", omitted)
	}
	dir := filepath.Join(t.TempDir(), "bans")
	s := &Service{SnapshotDir: dir}
	if err := s.updateSnapshot(capped, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	set, _ := loadSnapshot(t, dir)
	left := list[n-2].IP
	if has(set, left) || !has(set, list[n-1].IP) || !has(set, list[0].IP) {
		t.Fatalf("cap differs from the push: %s present=%v", left, has(set, left))
	}
	in := map[string]bool{}
	for _, b := range capped {
		in[b.IP] = true
	}
	if in[left] || len(in) != MaxBanEntries {
		t.Fatalf("capBans kept %d", len(in))
	}
}

// At startup the file is written at once (no interval), before the gateway starts.
func TestWriteSnapshotStartup(t *testing.T) {
	s, st, dir := snapSetup(t)
	ban(t, st, "192.0.2.60", "manual", nil)
	now := time.Now()
	if err := s.WriteSnapshot(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	ban(t, st, "192.0.2.61", "manual", nil)
	if err := s.WriteSnapshot(context.Background(), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	set, _ := loadSnapshot(t, dir)
	if !has(set, "192.0.2.60") || !has(set, "192.0.2.61") {
		t.Fatal("startup write missing")
	}
	// a deleted link is written again even when the bans did not change
	if err := os.Remove(filepath.Join(dir, SnapshotLink)); err != nil {
		t.Fatal(err)
	}
	if err := s.writeSnapshotNow(context.Background(), now.Add(time.Minute), false); err != nil {
		t.Fatal(err)
	}
	if SnapshotCurrent(dir) == "" {
		t.Fatal("link not restored")
	}
	// an empty list is a valid (empty) file
	s2, _, dir2 := snapSetup(t)
	if err := s2.WriteSnapshot(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	set, _ = loadSnapshot(t, dir2)
	if set.Ranges() != 0 {
		t.Fatal("empty list")
	}
}

// Unparsable keys are left out (and logged); a directory that cannot be written is an
// error, which sync logs without failing the push.
func TestSnapshotSkipsAndErrors(t *testing.T) {
	sn := &snapshot{dir: &ipset.Dir{Path: filepath.Join(t.TempDir(), "bans")}}
	buf := captureLog(t)
	wrote, _, info, err := sn.update([]store.IPBan{{IP: "not-an-ip"}, {IP: "192.0.2.1"}, {IP: "::ffff:192.0.2.2"}}, time.Now(), false)
	if err != nil || !wrote || info.Skipped != 1 || info.Ranges != 1 {
		t.Fatalf("wrote %v info %+v err %v", wrote, info, err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("left out")) {
		t.Fatalf("log: %s", buf)
	}
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, st, _ := snapSetup(t)
	s.SnapshotDir = filepath.Join(f, "bans") // under a file: cannot be created
	ban(t, st, "192.0.2.70", "manual", nil)
	if err := s.WriteSnapshot(context.Background(), time.Now()); err == nil {
		t.Fatal("no error")
	}
	if _, err := s.sync(context.Background(), time.Now(), false); err != nil {
		t.Fatalf("sync failed because of the snapshot: %v", err)
	}
}

// goldenStreamBans is shared with the gateway's Lua tests (gateway/test/stream_test.lua).
// Regenerate with CORVUS_UPDATE_GOLDEN=1.
const goldenStreamBans = "../../../gateway/test/testdata/stream-bans.bin"

func TestStreamBansGoldenFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bans")
	sn := &snapshot{dir: &ipset.Dir{Path: dir}}
	if _, _, _, err := sn.update([]store.IPBan{{IP: "192.0.2.7"}, {IP: "2001:db8::5"}, {IP: "2001:db8:1:2::/64"}, {IP: "2001:db8:9:9::/64"}}, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, SnapshotCurrent(dir)))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CORVUS_UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(goldenStreamBans, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	have, err := os.ReadFile(goldenStreamBans)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(have, data) {
		t.Fatalf("%s is out of date (CORVUS_UPDATE_GOLDEN=1)", goldenStreamBans)
	}
	t.Logf("golden %s", SnapshotCurrent(dir))
}

// A stream ban file that cannot be written is reported (status, metric, alert): the
// workers keep the previous list and their own status still says it is current.
func TestSnapshotWriteFailureReported(t *testing.T) {
	s, st, dir := snapSetup(t)
	ctx := context.Background()
	now := time.Now()
	ban(t, st, "192.0.2.1", "manual", nil)
	if err := s.WriteSnapshot(ctx, now); err != nil {
		t.Fatal(err)
	}
	if sb := s.Traffic.StreamBans(); sb.WriteError != "" {
		t.Fatalf("write error after a good write: %q", sb.WriteError)
	}
	// the directory becomes unusable (a file in its place fails for root too)
	moved := dir + ".old"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ban(t, st, "198.51.100.66", "manual", nil)
	if _, err := s.sync(ctx, now.Add(time.Minute), true); err != nil {
		t.Fatal(err)
	}
	sb := s.Traffic.StreamBans()
	if sb.WriteError == "" {
		t.Fatal("failed write not reported")
	}
	sb.OK, sb.Stale = true, false
	if sb.Healthy() {
		t.Fatal("healthy despite a failed write")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
	// the next successful write clears it
	if _, err := s.sync(ctx, now.Add(2*time.Minute), true); err != nil {
		t.Fatal(err)
	}
	if sb := s.Traffic.StreamBans(); sb.WriteError != "" {
		t.Fatalf("write error after recovery: %q", sb.WriteError)
	}
	set, _ := loadSnapshot(t, dir)
	if !has(set, "198.51.100.66") {
		t.Fatal("ban missing after recovery")
	}
}
