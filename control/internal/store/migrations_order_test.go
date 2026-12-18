package store

import (
	"io/fs"
	"strings"
	"testing"
)

// Migrations run in file name order and are recorded by name, so two files with the
// same number would run in an order that depends on the rest of their names. Every
// number is used once.
func TestMigrationNumbersUnique(t *testing.T) {
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil || len(names) == 0 {
		t.Fatalf("migrations: %v (%d files)", err, len(names))
	}
	seen := map[string]string{}
	for _, n := range names {
		base := strings.TrimPrefix(n, "migrations/")
		num, _, ok := strings.Cut(base, "_")
		if !ok || len(num) != 4 {
			t.Errorf("%s: name must start with a four-digit number and _", base)
			continue
		}
		if prev, dup := seen[num]; dup {
			t.Errorf("migration number %s used by %s and %s", num, prev, base)
		}
		seen[num] = base
	}
}
