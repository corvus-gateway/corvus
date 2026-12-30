package api

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"corvus/control/internal/validate"
)

// An imported certificate must always get a name certNameError accepts, or the
// console cannot save it again without renaming it first (issue #1186).
func TestZZNPMCertNames(t *testing.T) {
	long := strings.Repeat("x", certNameMaxRunes+1)
	for _, c := range []struct {
		name    string
		domains []string
		want    string
	}{
		{"My certificate", []string{"a.example.com"}, "My certificate"},
		{"", []string{"a.example.com", "b.example.com"}, "a.example.com, b.example.com"},
		{long, []string{"a.example.com"}, "a.example.com"},
		{"two\nlines", []string{"a.example.com"}, "a.example.com"},
		{"", nil, "npm-certificate-9"},
		{"", []string{""}, "npm-certificate-9"},
	} {
		if got := npmCertName(c.name, c.domains, 9); got != c.want {
			t.Errorf("npmCertName(%q, %q) = %q, want %q", c.name, c.domains, got, c.want)
		}
	}

	// A name built from many domains is cut to the limit, not rejected.
	many := make([]string, 12)
	for i := range many {
		many[i] = fmt.Sprintf("d%d.example.com", i)
	}
	got := npmCertName("", many, 9)
	if !validate.DisplayName(got, certNameMaxRunes) {
		t.Errorf("many domains: %q does not pass the name check", got)
	}
	if n := utf8.RuneCountInString(got); n != certNameMaxRunes {
		t.Errorf("many domains: %d characters, want %d", n, certNameMaxRunes)
	}

	// Multi-byte domains are cut on a rune boundary, so the name stays valid UTF-8.
	wide := []string{strings.Repeat("ü", 60), strings.Repeat("é", 60)}
	got = npmCertName("", wide, 9)
	if !utf8.ValidString(got) || !validate.DisplayName(got, certNameMaxRunes) {
		t.Errorf("multi-byte domains: %q is not a valid name", got)
	}
}

func TestZZNPMImportGivesImportedCertificatesAValidName(t *testing.T) {
	e := newFullEnv(t)
	ctx := context.Background()
	root := t.TempDir()
	data := filepath.Join(root, "npm", "data")
	longName := strings.Repeat("NPM certificate ", 9) // 144 characters
	domains := make([]string, 12)
	for i := range domains {
		domains[i] = fmt.Sprintf("d%d.example.com", i)
	}
	write := func(id int64, d ...string) {
		dir := filepath.Join(data, "custom_ssl", fmt.Sprintf("npm-%d", id))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		c, k := selfSigned(t, id, time.Now().Add(60*24*time.Hour), d...)
		_ = os.WriteFile(filepath.Join(dir, "fullchain.pem"), []byte(c), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "privkey.pem"), []byte(k), 0o600)
	}
	write(7, "long.example.com")
	write(8, domains...)
	rows := fmt.Sprintf(`
INSERT INTO setting VALUES ('default-site', 'Default Site', '', '444', '{}');
INSERT INTO user VALUES (1, 'ops@example.com', 0);
INSERT INTO certificate VALUES (7, 1, 'other', '%s', '["long.example.com"]', '{}', 0);
INSERT INTO certificate VALUES (8, 1, 'other', '', '["%s"]', '{}', 0);
`, longName, strings.Join(domains, `","`))
	db, err := sql.Open("sqlite", filepath.Join(data, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(zaNPMSchema + rows); err != nil {
		t.Fatal(err)
	}
	e.s.NPMImportDir = root

	e.must(200, "POST", "/api/import/npm/preview", map[string]any{})
	e.must(200, "POST", "/api/import/npm/apply", map[string]any{"proxy_host_ids": []int64{}, "redirection_host_ids": []int64{},
		"stream_ids": []int64{}, "certificate_ids": []int64{7, 8}, "access_list_ids": []int64{}})

	certs, err := e.s.Store.ListCertificates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, c := range certs {
		if errs := certNameError(c.Name); len(errs) > 0 {
			t.Errorf("imported certificate %d has a name the console rejects: %q", c.ID, c.Name)
		}
		names[fmt.Sprint(c.Domains[0])] = c.Name
	}
	if len(certs) != 2 {
		t.Fatalf("imported %d certificates, want 2: %v", len(certs), names)
	}
	// A name NPM had that is too long falls back to the certificate's domain.
	if got := names["long.example.com"]; got != "long.example.com" {
		t.Errorf("long NPM name: %q, want the domain", got)
	}
	// A name built from twelve domains is cut to the limit.
	if got := names["d0.example.com"]; utf8.RuneCountInString(got) != certNameMaxRunes {
		t.Errorf("many domains: %q (%d characters), want %d", got, utf8.RuneCountInString(got), certNameMaxRunes)
	}
}
