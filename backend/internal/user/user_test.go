package user

import (
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func TestRepository(t *testing.T) {
	userCols := []string{"id", "clerk_user_id"}

	t.Run("InitTable executes schema", func(t *testing.T) {
		db, fdb := testutil.NewDB(t)

		repo := NewRepository(db)
		if err := repo.InitTable(); err != nil {
			t.Fatalf("InitTable failed: %v", err)
		}
		if len(fdb.Queries) != 1 || !strings.Contains(fdb.Queries[0].SQL, "CREATE TABLE IF NOT EXISTS users") {
			t.Fatalf("unexpected queries: %v", fdb.Queries)
		}
	})

	t.Run("GetByClerkID found, not found, and error", func(t *testing.T) {
		db, _ := testutil.NewDB(t,
			testutil.Step{Cols: userCols, Rows: [][]driver.Value{{int64(7), "user_abc"}}},
			testutil.Step{Cols: userCols, Rows: nil},
			testutil.Step{Err: errors.New("db down")},
		)
		repo := NewRepository(db)

		u, err := repo.GetByClerkID("user_abc")
		if err != nil || u == nil || u.ID != 7 || u.ClerkUserID != "user_abc" {
			t.Fatalf("got (%+v, %v), want ID=7", u, err)
		}

		u, err = repo.GetByClerkID("missing")
		if err != nil || u != nil {
			t.Fatalf("expected (nil, nil) for missing user, got (%+v, %v)", u, err)
		}

		if _, err := repo.GetByClerkID("err"); err == nil {
			t.Fatal("expected db error")
		}
	})

	t.Run("Create returns created user", func(t *testing.T) {
		db, _ := testutil.NewDB(t,
			testutil.Step{Cols: userCols, Rows: [][]driver.Value{{int64(12), "user_new"}}},
		)
		repo := NewRepository(db)

		u, err := repo.Create("user_new")
		if err != nil || u == nil || u.ID != 12 || u.ClerkUserID != "user_new" {
			t.Fatalf("got (%+v, %v), want ID=12", u, err)
		}
	})
}

func TestServiceEnsureUser(t *testing.T) {
	userCols := []string{"id", "clerk_user_id"}

	t.Run("returns existing user without inserting", func(t *testing.T) {
		db, fdb := testutil.NewDB(t,
			testutil.Step{Cols: userCols, Rows: [][]driver.Value{{int64(5), "clerk_1"}}},
		)

		svc := NewService(NewRepository(db))
		id, err := svc.EnsureUser("clerk_1")
		if err != nil || id != 5 {
			t.Fatalf("got (%d, %v), want (5, nil)", id, err)
		}
		if fdb.Idx != 1 {
			t.Fatalf("expected 1 query, ran %d", fdb.Idx)
		}
	})

	t.Run("creates user when missing", func(t *testing.T) {
		db, fdb := testutil.NewDB(t,
			testutil.Step{Cols: userCols, Rows: nil},
			testutil.Step{Cols: userCols, Rows: [][]driver.Value{{int64(9), "clerk_2"}}},
		)

		svc := NewService(NewRepository(db))
		id, err := svc.EnsureUser("clerk_2")
		if err != nil || id != 9 {
			t.Fatalf("got (%d, %v), want (9, nil)", id, err)
		}
		if fdb.Idx != 2 {
			t.Fatalf("expected 2 queries, ran %d", fdb.Idx)
		}
	})

	t.Run("propagates lookup error", func(t *testing.T) {
		db, _ := testutil.NewDB(t,
			testutil.Step{Err: errors.New("connection lost")},
		)

		svc := NewService(NewRepository(db))
		if _, err := svc.EnsureUser("clerk_3"); err == nil {
			t.Fatal("expected error")
		}
	})
}
