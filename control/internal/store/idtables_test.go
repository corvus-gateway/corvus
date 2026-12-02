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

// replayTables applies the CREATE, RENAME and DROP TABLE statements of one
// migration to tables, the set of tables that have a generated "id" primary key.
func replayTables(tables map[string]bool, sql string) {
	for _, stmt := range strings.Split(sqlCommentRe.ReplaceAllString(sql, ""), ";") {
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

// No migration renames or drops a table yet, so the real files do not exercise
// those branches of replayTables.
func TestReplayTables(t *testing.T) {
	tables := map[string]bool{}
	replayTables(tables, `
		-- CREATE TABLE commented (id INTEGER PRIMARY KEY AUTOINCREMENT);
		CREATE TABLE a (
		    id   INTEGER PRIMARY KEY AUTOINCREMENT, -- generated; never reused
		    name TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE IF NOT EXISTS "b" ("id" integer primary key autoincrement);
		CREATE TABLE keyed (name TEXT PRIMARY KEY, a_id INTEGER NOT NULL);
		CREATE TABLE gone (id INTEGER PRIMARY KEY AUTOINCREMENT);
		CREATE INDEX a_name ON a(name);
	`)
	// A later migration rebuilds a, rebuilds b without its id, and drops gone.
	replayTables(tables, `
		CREATE TABLE a_new (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT);
		INSERT INTO a_new SELECT id, name FROM a;
		DROP TABLE a;
		ALTER TABLE a_new RENAME TO a;
		CREATE TABLE b_new (code TEXT PRIMARY KEY);
		DROP TABLE b;
		ALTER TABLE b_new RENAME TO b;
		DROP TABLE IF EXISTS gone;
		ALTER TABLE keyed RENAME TO keyed2;
		ALTER TABLE a RENAME COLUMN name TO label;
	`)
	var got []string
	for name := range tables {
		got = append(got, name)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != "a" {
		t.Fatalf("tables with a generated id: %v, want [a]", got)
	}
}

// migratedIDTables replays the embedded migrations in the order migrate()
// applies them.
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
		replayTables(tables, string(body))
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
