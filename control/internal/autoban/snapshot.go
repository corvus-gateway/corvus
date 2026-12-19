package autoban

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"corvus/control/internal/ipset"
	"corvus/control/internal/store"
)

// The ban list for TCP/UDP streams (ADR-008 M1). Streams have no shared memory the
// status port can push to (the stream subsystem's shared dicts are separate from
// http's), so the list reaches them as a range file (CVIPSET, control/internal/ipset) in
// SnapshotDir: <sha256>.bin plus a "current" symlink naming it. Every stream worker maps
// the file the link names (gateway/lua/corvus/stream.lua) and checks the link once per
// second. The file holds the same list sync pushes (after capBans): IPv4 addresses
// (/32), IPv6 addresses (/128) and IPv6 /64s. It has no expiry times: it is rewritten
// when the set of keys changes, so an expiry reaches streams with the next round.

// SnapshotMinInterval is the shortest time between two snapshot writes. A change inside
// it is written when it ends (Run's trailing write), not at the next 15-second round.
const SnapshotMinInterval = 5 * time.Second

// snapshotKeep is how long an old range file is kept after it was written, so a worker
// that read the link just before it changed can still open the file it names.
const snapshotKeep = time.Minute

// SnapshotLink is the name of the symlink to the current range file.
const SnapshotLink = "current"

type snapshot struct {
	dir       *ipset.Dir
	last      time.Time // last write
	keysHash  string    // hash of the sorted ban keys written last
	pendingAt time.Time // a change waits for this time (SnapshotMinInterval)
}

// SnapshotInfo describes the last write (for tests and logs).
type SnapshotInfo struct {
	Hash    string
	Ranges  int
	Skipped int // keys that are not an address or a network
}

// snapshotKeysHash hashes the ban keys of list in sorted order: the file only depends
// on them, so a changed expiry alone does not rewrite it.
func snapshotKeysHash(list []store.IPBan) string {
	keys := make([]string, len(list))
	for i, b := range list {
		keys[i] = b.IP
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// update writes list (already capped) when its keys changed since the last write. Within
// SnapshotMinInterval of the last write (unless force) it writes nothing and returns
// when to try again. An unchanged list is written again only when the link is missing.
func (sn *snapshot) update(list []store.IPBan, now time.Time, force bool) (wrote bool, retryAt time.Time, info SnapshotInfo, err error) {
	hash := snapshotKeysHash(list)
	link := filepath.Join(sn.dir.Path, SnapshotLink)
	if hash == sn.keysHash {
		if _, err := os.Stat(link); err == nil {
			sn.pendingAt = time.Time{}
			return false, time.Time{}, info, nil
		}
	}
	if !force && !sn.last.IsZero() && now.Sub(sn.last) < SnapshotMinInterval {
		sn.pendingAt = sn.last.Add(SnapshotMinInterval)
		return false, sn.pendingAt, info, nil
	}
	var b ipset.Builder
	for _, ban := range list {
		p, ok, perr := ipset.ParseEntry(ban.IP)
		if perr != nil || !ok {
			info.Skipped++
			continue
		}
		b.Add(p)
	}
	fi, err := sn.dir.WriteBuilder(&b)
	if err != nil {
		return false, time.Time{}, info, err
	}
	info.Hash, info.Ranges = fi.Hash, fi.Ranges
	prev, _ := os.Readlink(link)
	if err := swapLink(sn.dir.Path, fi.Hash+".bin"); err != nil {
		return false, time.Time{}, info, err
	}
	sn.gc(fi.Hash+".bin", filepath.Base(prev), now)
	if info.Skipped > 0 {
		slog.Warn("stream ban list: bans that are not an address or a network left out", "count", info.Skipped)
	}
	sn.last, sn.keysHash, sn.pendingAt = now, hash, time.Time{}
	return true, time.Time{}, info, nil
}

// swapLink points dir/current at name atomically (a new link renamed over the old one).
func swapLink(dir, name string) error {
	tmp := filepath.Join(dir, ".current.tmp")
	_ = os.Remove(tmp)
	if err := os.Symlink(name, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, SnapshotLink)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if f, err := os.Open(dir); err == nil {
		_ = f.Sync()
		f.Close()
	}
	return nil
}

// gc removes range files other than the current one, the previous one and those written
// in the last snapshotKeep.
func (sn *snapshot) gc(cur, prev string, now time.Time) {
	entries, err := os.ReadDir(sn.dir.Path)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !ipset.FileName.MatchString(name) || name == cur || name == prev {
			continue
		}
		if fi, err := e.Info(); err != nil || now.Sub(fi.ModTime()) < snapshotKeep {
			continue
		}
		_ = os.Remove(filepath.Join(sn.dir.Path, name))
	}
}

// activeCapped returns the active bans capped like the push (capBans) and how many
// were left out.
func (s *Service) activeCapped(ctx context.Context, now time.Time) ([]store.IPBan, int, error) {
	list, err := s.Store.ActiveBans(ctx, now)
	if err != nil {
		return nil, 0, err
	}
	list, omitted := capBans(list, MaxBanEntries)
	return list, omitted, nil
}

// updateSnapshot writes the stream ban file for list (see snapshot.update) and
// remembers when a change that had to wait must be written.
func (s *Service) updateSnapshot(list []store.IPBan, now time.Time, force bool) error {
	if s.SnapshotDir == "" {
		return nil
	}
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	if s.snap == nil || s.snap.dir.Path != s.SnapshotDir {
		s.snap = &snapshot{dir: &ipset.Dir{Path: s.SnapshotDir}}
	}
	_, retry, _, err := s.snap.update(list, now, force)
	s.snapRetry = retry
	// the outcome reaches the metric and the alert (a change that waits for
	// SnapshotMinInterval keeps the previous outcome)
	if s.Traffic != nil && (err != nil || retry.IsZero()) {
		s.Traffic.NoteStreamBanWrite(err)
	}
	if err != nil {
		return fmt.Errorf("stream ban list: %w", err)
	}
	return nil
}

// snapshotRetry returns when a change that waited for SnapshotMinInterval must be
// written (zero: nothing waits).
func (s *Service) snapshotRetry() time.Time {
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	return s.snapRetry
}

// writeSnapshotNow writes the stream ban file from the store (Run's trailing write).
func (s *Service) writeSnapshotNow(ctx context.Context, now time.Time, force bool) error {
	if s.SnapshotDir == "" {
		return nil
	}
	list, _, err := s.activeCapped(ctx, now)
	if err != nil {
		return err
	}
	return s.updateSnapshot(list, now, force)
}

// WriteSnapshot writes the stream ban file at once (startup, before the gateway starts):
// the gateway maps it when it loads its configuration.
func (s *Service) WriteSnapshot(ctx context.Context, now time.Time) error {
	if s.SnapshotDir == "" {
		return errors.New("no stream ban directory configured")
	}
	return s.writeSnapshotNow(ctx, now, true)
}

// SnapshotCurrent returns the name of the range file the link points at ("" = none).
func SnapshotCurrent(dir string) string {
	name, err := os.Readlink(filepath.Join(dir, SnapshotLink))
	if err != nil || strings.Contains(name, "/") {
		return ""
	}
	return name
}
