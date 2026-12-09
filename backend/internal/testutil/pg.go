package testutil

import (
	"database/sql"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// migrationsFile is the single file that holds every migration.
// Change this to your real filename.
const migrationsFile = "001_create_bible_verses.up.sql"

// NewPG returns a *sql.DB connected to a fresh, empty schema with the full
// migrations file applied. The schema is dropped when the test ends.
// Tests are skipped when TEST_DATABASE_URL is not set in the environment.
func NewPG(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres tests")
	}

	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open admin db: %v", err)
	}

	if _, err := admin.Exec("CREATE EXTENSION IF NOT EXISTS vector SCHEMA public"); err != nil {
		t.Fatalf("create vector extension: %v", err)
	}

	schema := fmt.Sprintf("t_%d_%d", time.Now().UnixNano(), rand.Intn(1_000_000))
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema+",public") // public keeps the pgvector type visible
	u.RawQuery = q.Encode()

	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}

	t.Cleanup(func() {
		db.Close()
		admin.Exec("DROP SCHEMA " + schema + " CASCADE")
		admin.Close()
	})

	_, thisFile, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations", migrationsFile)
	sqlText, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	if _, err := db.Exec(string(sqlText)); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	return db
}
