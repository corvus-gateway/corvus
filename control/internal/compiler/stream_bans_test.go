package compiler

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/store"
)

// IP bans on streams (ADR-008 M1): plain TCP and UDP check the client in the preread
// phase, TLS-terminating streams at the ClientHello (no preread: the handshake would
// already have sent the certificate); ignore_bans renders neither. The stream {} block
// loads corvus.stream with its shared dict.
func TestRenderStreamBans(t *testing.T) {
	ctx := context.Background()
	c, st, p, dir := streamEnv(t)
	cert := &store.Certificate{Name: "db", Kind: "custom", Domains: []string{"db.example.com"}, NotAfter: time.Now().Add(time.Hour)}
	if err := st.CreateCertificate(ctx, cert); err != nil {
		t.Fatal(err)
	}
	certDir := filepath.FromSlash(p.CertDir(cert.ID))
	os.MkdirAll(certDir, 0o755)
	os.WriteFile(filepath.Join(certDir, "fullchain.pem"), []byte("CERT"), 0o644)
	os.WriteFile(filepath.Join(certDir, "privkey.pem"), []byte("KEY"), 0o600)
	if err := st.SetNetwork(ctx, store.NetworkSettings{RealIPHeader: "X-Forwarded-For",
		ProxyProtocol: store.ProxyProtocol{Trusted: []string{"10.8.0.2"}}}); err != nil {
		t.Fatal(err)
	}
	streams := []*store.Stream{
		{IncomingPort: 2222, TCP: true, ForwardHost: "ssh", ForwardPort: 22, Enabled: true},                                                   // 1 plain TCP
		{IncomingPort: 5353, UDP: true, ForwardHost: "10.0.0.53", ForwardPort: 53, Enabled: true},                                             // 2 UDP
		{IncomingPort: 9993, TCP: true, ForwardHost: "imap", ForwardPort: 143, CertificateID: &cert.ID, Enabled: true},                        // 3 TLS
		{IncomingPort: 9994, TCP: true, ForwardHost: "imap", ForwardPort: 143, CertificateID: &cert.ID, Enabled: true, ProxyProtocolIn: true}, // 4 PROXY TLS
		{IncomingPort: 2223, TCP: true, UDP: true, ForwardHost: "ssh", ForwardPort: 22, Enabled: true, IgnoreBans: true},                      // 5 opted out
		{IncomingPort: 2224, TCP: true, UDP: true, ForwardHost: "game", ForwardPort: 7777, Enabled: true},                                     // 6 TCP + UDP
	}
	for _, s := range streams {
		if err := st.SaveStream(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "v1")
	if err := c.Render(ctx, st, out); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string { return readFile(t, filepath.Join(out, name)) }
	pre := func(id string) string { return `preread_by_lua_block { require("corvus.stream").check(` + id + `) }` }
	hello := func(id string) string {
		return `ssl_client_hello_by_lua_block { require("corvus.stream").check_hello(` + id + `) }`
	}
	for _, tc := range []struct {
		file       string
		pre, hello int
		id         string
	}{
		{"streams/1.conf", 1, 0, "1"},
		{"streams/2.conf", 1, 0, "2"},
		{"streams/3.conf", 0, 1, "3"},
		{"streams/4.conf", 0, 1, "4"},
		{"streams/5.conf", 0, 0, "5"},
		{"streams/6.conf", 2, 0, "6"},
	} {
		conf := read(tc.file)
		if n := strings.Count(conf, pre(tc.id)); n != tc.pre {
			t.Errorf("%s: %d preread checks, want %d\n%s", tc.file, n, tc.pre, conf)
		}
		if n := strings.Count(conf, hello(tc.id)); n != tc.hello {
			t.Errorf("%s: %d ClientHello checks, want %d\n%s", tc.file, n, tc.hello, conf)
		}
		if strings.Count(conf, "corvus.stream") != tc.pre+tc.hello {
			t.Errorf("%s: a check with another stream id\n%s", tc.file, conf)
		}
	}
	// the check sits inside the server, before proxy_pass
	s3 := read("streams/3.conf")
	if strings.Index(s3, "ssl_client_hello_by_lua_block") < strings.Index(s3, "ssl_certificate_key") ||
		strings.Index(s3, "ssl_client_hello_by_lua_block") > strings.Index(s3, "proxy_pass") {
		t.Errorf("hello check misplaced:\n%s", s3)
	}

	main := read("nginx.conf")
	i := strings.Index(main, "\nstream {")
	if i < 0 {
		t.Fatal("no stream block")
	}
	block := main[i:]
	for _, w := range []string{
		`lua_package_path "/opt/corvus/lua/?.lua;;";`,
		"lua_shared_dict corvus_stream 1m;",
		`require("corvus.stream").init("` + p.DataDir + `/run/bans", "` + p.DataDir + `/run/stream-bans-status.json")`,
		`init_worker_by_lua_block {`,
		`require("corvus.stream").start()`,
	} {
		if !strings.Contains(block, w) {
			t.Errorf("stream block: missing %q\n%s", w, block)
		}
	}
	if strings.Index(block, "corvus_stream 1m") > strings.Index(block, "include ") {
		t.Error("stream Lua settings after the includes")
	}
}

// Without streams there is no stream block, so nothing of the above.
func TestRenderStreamBansNoStreams(t *testing.T) {
	c, st, _, dir := streamEnv(t)
	out := filepath.Join(dir, "v1")
	if err := c.Render(context.Background(), st, out); err != nil {
		t.Fatal(err)
	}
	if main := readFile(t, filepath.Join(out, "nginx.conf")); strings.Contains(main, "corvus.stream") || strings.Contains(main, "corvus_stream ") {
		t.Fatal("stream Lua rendered without streams")
	}
}
