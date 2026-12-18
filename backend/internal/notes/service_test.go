package notes

import (
	"context"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func TestListNotes_AnonymousSearchSkipsEmbedding(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	pgInsertNote(t, db, me, "my-note")
	pgLinkNote(t, db, pgInsertNote(t, db, owner, "jmac-note"), jmac)

	svc := NewService(NewRepository(db), NewChunkRepository(db), nil, nil)
	calls := 0
	svc.embed = func(_ context.Context, _ string) ([]float32, error) {
		calls++
		return vec(1, 0), nil
	}
	f := NoteFilter{Query: "note", SourceIDs: []int{jmac}} // 3+ chars triggers meaning-based search

	t.Run("anonymous gets keyword results and never calls the embedder", func(t *testing.T) {
		calls = 0
		got, err := svc.ListNotes(context.Background(), 0, f)
		if err != nil {
			t.Fatal(err)
		}
		if s := sortedFilenames(got); s != "jmac-note" {
			t.Errorf("got %q, want jmac-note", s)
		}
		if calls != 0 {
			t.Errorf("embedder called %d times for an anonymous search, want 0", calls)
		}
	})

	t.Run("signed-in users still get meaning-based search", func(t *testing.T) {
		calls = 0
		got, err := svc.ListNotes(context.Background(), me, f)
		if err != nil {
			t.Fatal(err)
		}
		if s := sortedFilenames(got); s != "jmac-note,my-note" {
			t.Errorf("got %q, want jmac-note,my-note", s)
		}
		if calls != 1 {
			t.Errorf("embedder called %d times for a signed-in search, want 1", calls)
		}
	})
}

func TestListNotes_SourcesOnly_SearchLeavesOutOwnNotes(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")

	// neither filename matches the query, so only the meaning-based search can find them
	mine := pgInsertNote(t, db, me, "my-note")
	pub := pgInsertNote(t, db, owner, "jmac-note")
	pgLinkNote(t, db, pub, jmac)
	pgInsertChunk(t, db, me, mine, "x", vec(1, 0))
	pgInsertChunk(t, db, owner, pub, "y", vec(1, 0))

	svc := &Service{
		repo:      NewRepository(db),
		chunkRepo: NewChunkRepository(db),
		embed:     func(context.Context, string) ([]float32, error) { return vec(1, 0), nil },
	}

	got, err := svc.ListNotes(context.Background(), me, NoteFilter{Query: "forgiveness", SourceIDs: []int{jmac}})
	if err != nil || sortedFilenames(got) != "jmac-note,my-note" {
		t.Fatalf("default: got %q err=%v, want both notes", sortedFilenames(got), err)
	}

	got, err = svc.ListNotes(context.Background(), me, NoteFilter{Query: "forgiveness", SourceIDs: []int{jmac}, SourcesOnly: true})
	if err != nil || sortedFilenames(got) != "jmac-note" {
		t.Fatalf("sources only: got %q err=%v, want only the source's note", sortedFilenames(got), err)
	}
}
