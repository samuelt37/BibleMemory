package session

import (
	"database/sql"
	"reflect"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func pgInsertUser(t *testing.T, db *sql.DB, clerkID string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(
		`INSERT INTO users (clerk_user_id) VALUES ($1) RETURNING id`, clerkID,
	).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func pgAgeSession(t *testing.T, db *sql.DB, sessionID, hoursAgo int) {
	t.Helper()
	if _, err := db.Exec(
		`UPDATE memory_sessions SET created_at = now() - make_interval(hours => $2) WHERE id = $1`,
		sessionID, hoursAgo,
	); err != nil {
		t.Fatalf("age session: %v", err)
	}
}

func ip(v int) *int { return &v }

func TestRepo_Create_PersistsRangesAndBookmarked(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	u := pgInsertUser(t, db, "u1")

	ranges := []ScriptureRange{
		{StartBookID: 43, StartChapter: 3, StartVerse: ip(16), EndBookID: 43, EndChapter: 3, EndVerse: ip(18)},
		{StartBookID: 1, StartChapter: 1, StartVerse: nil, EndBookID: 1, EndChapter: 2, EndVerse: nil},
	}

	created, err := repo.Create(u, ranges, true)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == 0 || created.UserID != u || !created.Bookmarked || created.CreatedAt.IsZero() {
		t.Fatalf("unexpected created session: %+v", created)
	}
	if !reflect.DeepEqual(created.Ranges, ranges) {
		t.Fatalf("ranges = %+v, want %+v", created.Ranges, ranges)
	}
}

func TestRepo_ListHistory_OwnNewestFirstWithLimit(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	u := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")

	empty, err := repo.ListHistory(u, 10)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty history: got=%v err=%v", empty, err)
	}

	sOld, err := repo.Create(u, []ScriptureRange{{StartBookID: 1, StartChapter: 1, EndBookID: 1, EndChapter: 1}}, false)
	if err != nil {
		t.Fatal(err)
	}
	sMid, err := repo.Create(u, []ScriptureRange{{StartBookID: 2, StartChapter: 1, EndBookID: 2, EndChapter: 1}}, false)
	if err != nil {
		t.Fatal(err)
	}
	sNew, err := repo.Create(u, []ScriptureRange{{StartBookID: 3, StartChapter: 1, EndBookID: 3, EndChapter: 1}}, true)
	if err != nil {
		t.Fatal(err)
	}
	sOther, err := repo.Create(other, []ScriptureRange{{StartBookID: 43, StartChapter: 3, EndBookID: 43, EndChapter: 3}}, true)
	if err != nil {
		t.Fatal(err)
	}

	pgAgeSession(t, db, sOld.ID, 4)
	pgAgeSession(t, db, sMid.ID, 3)
	pgAgeSession(t, db, sNew.ID, 2)
	pgAgeSession(t, db, sOther.ID, 1)

	got, err := repo.ListHistory(u, 2)
	if err != nil {
		t.Fatalf("ListHistory: %v", err)
	}
	if len(got) != 2 || got[0].ID != sNew.ID || got[1].ID != sMid.ID {
		t.Fatalf("got IDs %v, want [%d, %d]", []int{got[0].ID, got[1].ID}, sNew.ID, sMid.ID)
	}
}

func TestRepo_ListBookmarked_AndSetBookmarked_OwnerOnly(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")

	r := []ScriptureRange{{StartBookID: 43, StartChapter: 3, EndBookID: 43, EndChapter: 3}}
	unbookmarked, err := repo.Create(owner, r, false)
	if err != nil {
		t.Fatal(err)
	}
	olderBM, err := repo.Create(owner, r, true)
	if err != nil {
		t.Fatal(err)
	}
	newerBM, err := repo.Create(owner, r, true)
	if err != nil {
		t.Fatal(err)
	}
	otherBM, err := repo.Create(other, r, true)
	if err != nil {
		t.Fatal(err)
	}

	pgAgeSession(t, db, olderBM.ID, 3)
	pgAgeSession(t, db, newerBM.ID, 1)

	bms, err := repo.ListBookmarked(owner)
	if err != nil {
		t.Fatalf("ListBookmarked: %v", err)
	}
	if len(bms) != 2 || bms[0].ID != newerBM.ID || bms[1].ID != olderBM.ID {
		t.Fatalf("got bookmarked=%+v, want [%d, %d]", bms, newerBM.ID, olderBM.ID)
	}

	// Non-owner cannot change bookmark state
	if err := repo.SetBookmarked(other, unbookmarked.ID, true); err != nil {
		t.Fatalf("SetBookmarked non-owner: %v", err)
	}
	bms, err = repo.ListBookmarked(owner)
	if err != nil || len(bms) != 2 {
		t.Fatalf("non-owner modified bookmark: bms=%+v err=%v", bms, err)
	}
	_ = otherBM

	// Owner can bookmark and unbookmark
	if err := repo.SetBookmarked(owner, unbookmarked.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetBookmarked(owner, olderBM.ID, false); err != nil {
		t.Fatal(err)
	}
	bms, err = repo.ListBookmarked(owner)
	if err != nil || len(bms) != 2 || bms[0].ID != unbookmarked.ID || bms[1].ID != newerBM.ID {
		t.Fatalf("after toggles got %+v, want [%d, %d]", bms, unbookmarked.ID, newerBM.ID)
	}
}

func TestRepo_Delete_OwnerOnly(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")

	s, err := repo.Create(owner, []ScriptureRange{{StartBookID: 1, StartChapter: 1, EndBookID: 1, EndChapter: 1}}, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := repo.Delete(other, s.ID); err != nil {
		t.Fatalf("Delete non-owner: %v", err)
	}
	hist, err := repo.ListHistory(owner, 10)
	if err != nil || len(hist) != 1 {
		t.Fatalf("non-owner deleted session: hist=%+v err=%v", hist, err)
	}

	if err := repo.Delete(owner, s.ID); err != nil {
		t.Fatalf("Delete owner: %v", err)
	}
	hist, err = repo.ListHistory(owner, 10)
	if err != nil || len(hist) != 0 {
		t.Fatalf("owner delete did not remove session: hist=%+v err=%v", hist, err)
	}
}
