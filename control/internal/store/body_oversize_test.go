package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Upgrade: a host stored by a version without body_oversize keeps letting bodies above
// the inspection limit through (stored explicitly, so the console shows it) and has no
// exemptions. The settings survive a save.
func TestBodyOversizeUpgradeKeepsPass(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "corvus.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`ALTER TABLE proxy_hosts DROP COLUMN body_oversize`,
		`ALTER TABLE proxy_hosts DROP COLUMN body_oversize_pass`,
		`ALTER TABLE proxy_hosts DROP COLUMN exploit_exempt`,
		`DELETE FROM schema_migrations WHERE version = '0038_body_oversize_exploit_exempt'`,
		`INSERT INTO proxy_hosts(domains, forward_scheme, forward_host, forward_port, body_inspection, created_at, updated_at)
		 VALUES ('["old.example.com"]', 'http', '10.0.0.5', 80, 'block', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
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
	if old.BodyOversize != BodyOversizePass || len(old.BodyOversizePassPaths) != 0 || len(old.ExploitExempt) != 0 {
		t.Fatalf("an existing host must keep letting large bodies pass: %+v", old)
	}
	if old.BodyOversizePassPaths == nil || old.ExploitExempt == nil {
		t.Fatal("lists must read as empty, not null")
	}

	old.BodyOversize = BodyOversizeBlock
	old.BodyOversizePassPaths = []string{"/upload"}
	old.ExploitExempt = []ExploitExemption{{Category: "sqli", Path: "/search"}}
	if err := s.SaveProxyHost(ctx, &old); err != nil {
		t.Fatal(err)
	}
	got, err := s.ProxyHostByID(ctx, old.ID)
	if err != nil || got.BodyOversize != BodyOversizeBlock || len(got.BodyOversizePassPaths) != 1 || got.BodyOversizePassPaths[0] != "/upload" ||
		len(got.ExploitExempt) != 1 || got.ExploitExempt[0] != old.ExploitExempt[0] {
		t.Fatalf("round trip: %+v %v", got, err)
	}

	// a row saved without the setting (callers that do not know it) lets bodies pass
	n := &ProxyHost{Domains: []string{"new.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80}
	if err := s.SaveProxyHost(ctx, n); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProxyHostByID(ctx, n.ID); got.BodyOversize != BodyOversizePass {
		t.Fatalf("empty setting stored as %q", got.BodyOversize)
	}
}
