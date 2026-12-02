package store

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	sqlCommentRe  = regexp.MustCompile(`--[^\n]*`)
	createTableRe = regexp.MustCompile(`(?is)^CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?"?(\w+)"?\s*\((.*)\)`)
	idColumnRe    = regexp.MustCompile(`(?i)(?:^|,)\s*"?id"?\s+INTEGER\s+PRIMARY\s+KEY\s+AUTOINCREMENT\b`)
	renameTableRe = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+"?(\w+)"?\s+RENAME\s+TO\s+"?(\w+)"?`)
	dropTableRe   = regexp.MustCompile(`(?is)^DROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?"?(\w+)"?`)
)

// migratedIDTables replays the CREATE, RENAME and DROP TABLE statements of the
// embedded migrations in order and returns the tables that end up with a
// generated "id" primary key.
func migratedIDTables(t *testing.T) map[string]bool {
	t.Helper()
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil || len(names) == 0 {
		t.Fatalf("no embedded migrations: %v", err)
	}
	sort.Strings(names)
	tables := map[string]bool{}
	for _, name := range names {
		body, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range strings.Split(sqlCommentRe.ReplaceAllString(string(body), ""), ";") {
			stmt = strings.TrimSpace(stmt)
			if m := createTableRe.FindStringSubmatch(stmt); m != nil {
				if idColumnRe.MatchString(m[2]) {
					tables[m[1]] = true
				}
			} else if m := renameTableRe.FindStringSubmatch(stmt); m != nil {
				if tables[m[1]] {
					delete(tables, m[1])
					tables[m[2]] = true
				}
			} else if m := dropTableRe.FindStringSubmatch(stmt); m != nil {
				delete(tables, m[1])
			}
		}
	}
	return tables
}

// idTables is maintained by hand. A table missing from it gets no RETURNING id
// on PostgreSQL, so LastInsertId fails there while SQLite keeps working.
func TestIDTablesMatchMigrations(t *testing.T) {
	want := migratedIDTables(t)
	var missing, stale []string
	for name := range want {
		if !idTables[name] {
			missing = append(missing, name)
		}
	}
	for name := range idTables {
		if !want[name] {
			stale = append(stale, name)
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	if len(missing) > 0 {
		t.Errorf("tables with an AUTOINCREMENT id in the migrations but not in idTables (dialect.go): %s", strings.Join(missing, ", "))
	}
	if len(stale) > 0 {
		t.Errorf("idTables (dialect.go) lists tables that have no AUTOINCREMENT id in the migrations: %s", strings.Join(stale, ", "))
	}
}
