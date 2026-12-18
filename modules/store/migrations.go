// modules/store/migrations.go
// Loads, parses and orders the SQL migrations embedded in the binary.
// Used by Open and OpenReadOnly in store.go; depends only on the standard library.

package store

import (
	"cmp"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// migrationsFS holds the files of the migrations directory. The numeric prefix
// of each filename ("0001_init.sql" -> 1) is its schema version.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

const migrationsDir = "migrations"

// Migration is one versioned step of the schema.
type Migration struct {
	Version int
	SQL     string
}

// loadMigrations returns the embedded migrations sorted by ascending version.
func loadMigrations() ([]Migration, error) {
	return loadMigrationsFrom(migrationsFS)
}

// loadMigrationsFrom reads migrations/*.sql from fsys. It fails when a file
// has no valid numeric prefix, when two files share a version, or when the SQL
// of a file is empty after trimming whitespace. Other files are ignored.
func loadMigrationsFrom(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w: %w", ErrMigrationFailed, err)
	}

	var ms []Migration
	names := make(map[int]string)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || path.Ext(name) != ".sql" {
			continue
		}
		version, err := parseVersion(name)
		if err != nil {
			return nil, err
		}
		if other, dup := names[version]; dup {
			return nil, fmt.Errorf("migrations %q and %q share version %d: %w", other, name, version, ErrMigrationFailed)
		}
		names[version] = name

		data, err := fs.ReadFile(fsys, path.Join(migrationsDir, name))
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w: %w", name, ErrMigrationFailed, err)
		}
		if strings.TrimSpace(string(data)) == "" {
			return nil, fmt.Errorf("migration %q is empty: %w", name, ErrMigrationFailed)
		}
		ms = append(ms, Migration{Version: version, SQL: string(data)})
	}

	slices.SortFunc(ms, func(a, b Migration) int { return cmp.Compare(a.Version, b.Version) })
	return ms, nil
}

// parseVersion extracts the version from a filename such as "0001_init.sql".
func parseVersion(name string) (int, error) {
	prefix, _, found := strings.Cut(strings.TrimSuffix(name, ".sql"), "_")
	if !found {
		prefix = strings.TrimSuffix(name, ".sql")
	}
	version, err := strconv.Atoi(prefix)
	if err != nil || version <= 0 {
		return 0, fmt.Errorf("migration %q: filename must start with a positive number: %w", name, ErrMigrationFailed)
	}
	return version, nil
}

// latestVersion returns the highest version in ms, or 0 when ms is empty.
func latestVersion(ms []Migration) int {
	latest := 0
	for _, m := range ms {
		latest = max(latest, m.Version)
	}
	return latest
}
