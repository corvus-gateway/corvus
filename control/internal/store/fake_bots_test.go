package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Upgrade: hosts stored before the fake-bot setting read "off" (nothing changes for
// them), and their under-attack configuration has no verified_bots (nil = on). The
// setting survives a save; the global bot settings default to reverse DNS off.
func TestMigrationFakeBotsDefaultOff(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "corvus.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`ALTER TABLE proxy_hosts DROP COLUMN fake_bots`,
		`DELETE FROM schema_migrations WHERE version = '0044_fake_bots'`,
		`INSERT INTO proxy_hosts(domains, forward_scheme, forward_host, forward_port, under_attack, under_attack_config, created_at, updated_at)
		 VALUES ('["old.example.com"]', 'http', '10.0.0.5', 80, 'on', '{"mode":"js","difficulty":16}', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	} {
		if _, err := s.q.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	s.Close()

	s, err = Open(path) // the upgrade
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hosts, err := s.ListProxyHosts(ctx)
	if err != nil || len(hosts) != 1 {
		t.Fatalf("hosts: %v %v", hosts, err)
	}
	old := hosts[0]
	if old.FakeBots != FakeBotsOff || old.UnderAttackConfig.VerifiedBots != nil || !old.UnderAttackConfig.LetsVerifiedBots() {
		t.Fatalf("an existing host must keep fake bots off and let verified bots through: %+v", old)
	}
	off := false
	old.FakeBots = FakeBotsChallenge
	old.UnderAttackConfig.VerifiedBots = &off
	if err := s.SaveProxyHost(ctx, &old); err != nil {
		t.Fatal(err)
	}
	got, err := s.ProxyHostByID(ctx, old.ID)
	if err != nil || got.FakeBots != FakeBotsChallenge || got.UnderAttackConfig.LetsVerifiedBots() {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	// a host saved without the field stores off
	n := ProxyHost{Domains: []string{"new.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80}
	if err := s.SaveProxyHost(ctx, &n); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProxyHostByID(ctx, n.ID); got.FakeBots != FakeBotsOff {
		t.Fatalf("new host: %q", got.FakeBots)
	}

	b, err := s.BotSettings(ctx)
	if err != nil || b.ReverseDNS {
		t.Fatalf("bot settings default: %+v %v", b, err)
	}
	if err := s.SetBotSettings(ctx, BotSettings{ReverseDNS: true}); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.BotSettings(ctx); !b.ReverseDNS {
		t.Fatal("bot settings not stored")
	}
	if _, err := s.q.ExecContext(ctx, `UPDATE meta SET value = 'x' WHERE key = 'bots'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BotSettings(ctx); err == nil {
		t.Fatal("damaged settings read without error")
	}
}
