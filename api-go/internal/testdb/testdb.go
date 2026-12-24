// Package testdb gives tests a real, throwaway PostgreSQL server. It starts its
// own server on a private socket in a temporary directory and removes it after
// the test, so it never touches an existing database.
package testdb

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	_ "github.com/lib/pq" // PostgreSQL driver
)

// Open starts a server and applies every up migration.
func Open(t *testing.T) *sql.DB {
	t.Helper()
	db := OpenEmpty(t)
	Migrate(t, db, "", "")
	return db
}

// OpenEmpty starts a server with an empty database. Without PostgreSQL binaries
// the test is skipped on a laptop, but fails in CI, where a silent skip would
// look like a pass.
func OpenEmpty(t *testing.T) *sql.DB {
	t.Helper()
	bin := findBinaries()
	if bin == "" {
		const message = "no PostgreSQL server binaries (set TEST_POSTGRES_BIN to the directory with initdb)"
		if os.Getenv("CI") != "" {
			t.Fatal(message)
		}
		t.Skip(message)
	}

	// Unix socket paths are limited to about 100 bytes, so t.TempDir() is too long.
	dir, err := os.MkdirTemp("", "pg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	data := filepath.Join(dir, "data")
	run(t, filepath.Join(bin, "initdb"), "-D", data, "-U", "postgres", "-A", "trust", "-E", "UTF8", "--no-sync")
	run(t, filepath.Join(bin, "pg_ctl"), "-D", data, "-w", "-l", filepath.Join(dir, "log"),
		"-o", fmt.Sprintf("-k %s -c listen_addresses='' -c fsync=off", dir), "start")
	t.Cleanup(func() {
		_ = exec.Command(filepath.Join(bin, "pg_ctl"), "-D", data, "-m", "immediate", "-w", "stop").Run()
	})

	db, err := sql.Open("postgres", fmt.Sprintf("host=%s user=postgres dbname=postgres sslmode=disable", dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	return db
}

// Migrate applies the up migrations whose number is after `after` and not
// beyond `through`; an empty bound is open.
func Migrate(t *testing.T, db *sql.DB, after, through string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(migrationsDir(), "*.up.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations found: %v", err)
	}
	sort.Strings(files)
	for _, path := range files {
		number, _, _ := strings.Cut(filepath.Base(path), "_")
		if number <= after || (through != "" && number > through) {
			continue
		}
		Apply(t, db, filepath.Base(path))
	}
}

const extension = `CREATE EXTENSION IF NOT EXISTS "uuid-ossp";`

// Apply runs one file of the migrations directory.
func Apply(t *testing.T, db *sql.DB, name string) {
	t.Helper()
	statements, err := os.ReadFile(filepath.Join(migrationsDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	text := string(statements)
	if strings.Contains(text, extension) {
		var bundled bool
		if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'uuid-ossp')`).Scan(&bundled); err != nil {
			t.Fatal(err)
		}
		if !bundled {
			// A PostgreSQL without the contrib modules.
			text = strings.ReplaceAll(text, extension, "CREATE OR REPLACE FUNCTION uuid_generate_v4() RETURNS uuid LANGUAGE sql AS 'SELECT gen_random_uuid()';")
		}
	}
	if _, err := db.Exec(text); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "migrations")
}

func findBinaries() string {
	candidates := []string{os.Getenv("TEST_POSTGRES_BIN")}
	if path, err := exec.LookPath("initdb"); err == nil {
		candidates = append(candidates, filepath.Dir(path))
	}
	installed, _ := filepath.Glob("/usr/lib/postgresql/*/bin")
	sort.Sort(sort.Reverse(sort.StringSlice(installed)))
	for _, dir := range append(candidates, installed...) {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "initdb")); err == nil {
			return dir
		}
	}
	return ""
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	// pg_ctl leaves the server running with the inherited output, so the output
	// goes to a file: a pipe would never close.
	output, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	command := exec.Command(name, args...)
	command.Stdout, command.Stderr = output, output
	if err := command.Run(); err != nil {
		text, _ := os.ReadFile(output.Name())
		t.Fatalf("%s: %v\n%s", filepath.Base(name), err, text)
	}
}
