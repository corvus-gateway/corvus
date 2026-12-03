package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Upgrade: a host stored by a version without backend_tls keeps working the way the
// gateway treated it then (no certificate verification), and that state is stored
// explicitly, so the console shows it. The settings survive a save.
func TestBackendTLSUpgradeKeepsVerificationOff(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "corvus.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Back to the schema of the previous release: no column, migration not applied,
	// one HTTPS host written the way that release wrote it.
	for _, q := range []string{
		`ALTER TABLE proxy_hosts DROP COLUMN backend_tls`,
		`DELETE FROM schema_migrations WHERE version = '0037_backend_tls'`,
		`INSERT INTO proxy_hosts(domains, forward_scheme, forward_host, forward_port, created_at, updated_at)
		 VALUES ('["old.example.com"]', 'https', '10.0.0.5', 8443, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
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
	if old.BackendTLS.Verify || old.BackendTLS.Name != "" || old.BackendTLS.CA != "" {
		t.Fatalf("an existing host must have verification off after the upgrade: %+v", old.BackendTLS)
	}
	var raw string
	if err := s.q.QueryRowContext(ctx, `SELECT backend_tls FROM proxy_hosts WHERE id = ?`, old.ID).Scan(&raw); err != nil || raw != `{"verify":false}` {
		t.Fatalf("stored state must be explicit: %q %v", raw, err)
	}

	// turning it on, with a name and a CA, is stored and read back
	old.BackendTLS = BackendTLS{Verify: true, Name: "app.internal", CA: "-----BEGIN CERTIFICATE-----\nx\n-----END CERTIFICATE-----\n"}
	if err := s.SaveProxyHost(ctx, &old); err != nil {
		t.Fatal(err)
	}
	got, err := s.ProxyHostByID(ctx, old.ID)
	if err != nil || got.BackendTLS != old.BackendTLS {
		t.Fatalf("round trip: %+v %v", got.BackendTLS, err)
	}

	// a new row keeps what it is given
	n := &ProxyHost{Domains: []string{"new.example.com"}, ForwardScheme: "https", ForwardHost: "app", ForwardPort: 443, BackendTLS: BackendTLS{Verify: true}}
	if err := s.SaveProxyHost(ctx, n); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProxyHostByID(ctx, n.ID); !got.BackendTLS.Verify {
		t.Fatal("new host: verification lost")
	}
}
