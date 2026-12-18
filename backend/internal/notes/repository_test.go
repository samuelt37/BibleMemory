package notes

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/pgvector/pgvector-go"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

// ---- helpers ---------------------------------------------------------------

func ip(i int) *int { return &i }

// vec builds a 768-dim embedding with the first two components set.
// vec(1,0) vs vec(1,0) has cosine distance 0; vec(1,0) vs vec(0,1) has distance 1.
func vec(a, b float32) []float32 {
	v := make([]float32, 768)
	v[0], v[1] = a, b
	return v
}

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

func pgInsertNote(t *testing.T, db *sql.DB, userID int, filename string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(
		`INSERT INTO notes (user_id, filename) VALUES ($1, $2) RETURNING id`, userID, filename,
	).Scan(&id); err != nil {
		t.Fatalf("insert note: %v", err)
	}
	return id
}

// pgInsertChunk inserts a chunk; a nil embedding is stored as NULL.
func pgInsertChunk(t *testing.T, db *sql.DB, userID, noteID int, content string, emb []float32) int {
	t.Helper()
	var arg any
	if emb != nil {
		arg = pgvector.NewVector(emb)
	}
	var id int
	if err := db.QueryRow(
		`INSERT INTO note_chunks (note_id, user_id, content, embedding) VALUES ($1, $2, $3, $4) RETURNING id`,
		noteID, userID, content, arg,
	).Scan(&id); err != nil {
		t.Fatalf("insert chunk: %v", err)
	}
	return id
}

func pgInsertRef(t *testing.T, db *sql.DB, userID, noteID, chunkID, bookID int, chapter *int, source string) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, chapter, source) VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, noteID, chunkID, bookID, chapter, source,
	); err != nil {
		t.Fatalf("insert ref: %v", err)
	}
}

// pgAge makes a note look like it was created hoursAgo hours ago (for ordering tests).
func pgAge(t *testing.T, db *sql.DB, noteID, hoursAgo int) {
	t.Helper()
	if _, err := db.Exec(
		`UPDATE notes SET created_at = now() - make_interval(hours => $2) WHERE id = $1`, noteID, hoursAgo,
	); err != nil {
		t.Fatalf("age note: %v", err)
	}
}

func pgCount(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func filenames(ns []Note) string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Filename)
	}
	return strings.Join(out, ",")
}

func pgInsertSource(t *testing.T, db *sql.DB, ownerID int, name, status string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(
		`INSERT INTO public_sources (name, owner_user_id, status) VALUES ($1, $2, $3) RETURNING id`,
		name, ownerID, status,
	).Scan(&id); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	return id
}

// pgLinkNote links a note into a source the way the app will: live when the
// source is published, pending (published_at NULL) otherwise.
func pgLinkNote(t *testing.T, db *sql.DB, noteID, sourceID int) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO public_source_notes (source_id, note_id, published_at)
		 SELECT id, $2, CASE WHEN status = 'published' THEN now() END
		 FROM public_sources WHERE id = $1
		 ON CONFLICT (source_id, note_id) DO NOTHING`,
		sourceID, noteID,
	); err != nil {
		t.Fatalf("link note: %v", err)
	}
}

func pgLinkNoteLive(t *testing.T, db *sql.DB, noteID, sourceID int) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO public_source_notes (source_id, note_id, published_at) VALUES ($1, $2, now())`,
		sourceID, noteID,
	); err != nil {
		t.Fatalf("link note live: %v", err)
	}
}

func pgLinkNotePending(t *testing.T, db *sql.DB, noteID, sourceID int) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO public_source_notes (source_id, note_id) VALUES ($1, $2)`,
		sourceID, noteID,
	); err != nil {
		t.Fatalf("link note pending: %v", err)
	}
}

func hitContents(hits []ChunkHit) string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Content)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func sortedFilenames(ns []Note) string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Filename)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// ---- access rule (TDD) -----------------------------------------------------

// Guard for everything that follows: a private note is readable only by its owner.
// Caller id 0 means an anonymous visitor.
func TestAccess_PrivateNote_ReadableOnlyByOwner(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)

	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	noteID := pgInsertNote(t, db, owner, "private.txt")

	cases := []struct {
		name   string
		caller int
		want   bool
	}{
		{"owner", owner, true},
		{"other user", other, false},
		{"anonymous", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.GetReadable(tc.caller, noteID)
			if err != nil {
				t.Fatalf("GetReadable: %v", err)
			}
			if (got != nil) != tc.want {
				t.Errorf("readable = %v, want %v", got != nil, tc.want)
			}
		})
	}
}

// ---- Repository: characterization tests ------------------------------------

func TestRepo_CreateNote(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	u := pgInsertUser(t, db, "u")

	n, err := repo.CreateNote(u, "a.pdf", "key/a.pdf", "application/pdf", 123)
	if err != nil {
		t.Fatal(err)
	}
	if n.ID == 0 || n.UserID != u || n.Filename != "a.pdf" || n.Status != "processing" {
		t.Fatalf("unexpected note: %+v", n)
	}
}

func TestRepo_CreateTextNote(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	u := pgInsertUser(t, db, "u")

	n, err := repo.CreateTextNote(u, "typed", "For God so loved the world")
	if err != nil {
		t.Fatal(err)
	}
	if n.SourceType != "text" || n.Status != "processing" {
		t.Fatalf("unexpected note: %+v", n)
	}
	var raw string
	if err := db.QueryRow(`SELECT raw_text FROM notes WHERE id = $1`, n.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != "For God so loved the world" {
		t.Fatalf("raw_text = %q", raw)
	}
}

func TestRepo_GetByID_OnlyReturnsOwnNotes(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	id := pgInsertNote(t, db, owner, "mine.txt")

	if got, err := repo.GetByID(owner, id); err != nil || got == nil || got.ID != id {
		t.Fatalf("owner: got=%+v err=%v", got, err)
	}
	if got, err := repo.GetByID(other, id); err != nil || got != nil {
		t.Fatalf("other user: got=%+v err=%v, want nil,nil", got, err)
	}
	if got, err := repo.GetByID(owner, id+999); err != nil || got != nil {
		t.Fatalf("missing id: got=%+v err=%v, want nil,nil", got, err)
	}
}

func TestRepo_UpdateStatus(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	u := pgInsertUser(t, db, "u")
	id := pgInsertNote(t, db, u, "n")

	if err := repo.UpdateStatus(id, "ready"); err != nil {
		t.Fatal(err)
	}
	var status string
	db.QueryRow(`SELECT status FROM notes WHERE id = $1`, id).Scan(&status)
	if status != "ready" {
		t.Fatalf("status = %q", status)
	}
}

func TestRepo_UpdateRawText(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	u := pgInsertUser(t, db, "u")
	id := pgInsertNote(t, db, u, "n")

	if err := repo.UpdateRawText(id, "new text"); err != nil {
		t.Fatal(err)
	}
	var raw string
	db.QueryRow(`SELECT raw_text FROM notes WHERE id = $1`, id).Scan(&raw)
	if raw != "new text" {
		t.Fatalf("raw_text = %q", raw)
	}
}

func TestRepo_Delete_OwnerOnly_AndCascades(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	id := pgInsertNote(t, db, owner, "n")
	chunk := pgInsertChunk(t, db, owner, id, "x", nil)
	pgInsertRef(t, db, owner, id, chunk, 43, ip(3), "auto")

	if err := repo.Delete(other, id); err != nil {
		t.Fatal(err)
	}
	if pgCount(t, db, `SELECT count(*) FROM notes WHERE id = $1`, id) != 1 {
		t.Fatal("non-owner deleted the note")
	}

	if err := repo.Delete(owner, id); err != nil {
		t.Fatal(err)
	}
	if pgCount(t, db, `SELECT count(*) FROM notes`) != 0 ||
		pgCount(t, db, `SELECT count(*) FROM note_chunks`) != 0 ||
		pgCount(t, db, `SELECT count(*) FROM chunk_refs`) != 0 {
		t.Fatal("delete did not cascade to chunks and refs")
	}
}

func TestRepo_GetSegments_NoneReturnsNil(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	u := pgInsertUser(t, db, "u")
	id := pgInsertNote(t, db, u, "n")

	if got, err := repo.GetSegments(id); err != nil || got != nil {
		t.Fatalf("got=%v err=%v, want nil,nil", got, err)
	}
}

// ---- ChunkRepository: characterization tests -------------------------------

func TestChunkRepo_Create_SkipsUntaggedRefs(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	note := pgInsertNote(t, db, u, "n")

	refs := []verseRef{{BookID: ip(43), Chapter: ip(3)}, {}} // second has no book: skipped
	if err := repo.Create(u, note, "content", vec(1, 0), refs, nil); err != nil {
		t.Fatal(err)
	}
	if pgCount(t, db, `SELECT count(*) FROM note_chunks WHERE note_id = $1`, note) != 1 {
		t.Fatal("want 1 chunk")
	}
	if pgCount(t, db, `SELECT count(*) FROM chunk_refs WHERE note_id = $1 AND source = 'auto'`, note) != 1 {
		t.Fatal("want exactly 1 auto ref (untagged ref skipped)")
	}
}

func TestChunkRepo_CreateWithRefs_MarksUserSource(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	note := pgInsertNote(t, db, u, "n")

	id, err := repo.CreateWithRefs(context.Background(), u, note, "highlight", vec(1, 0),
		[]verseRef{{BookID: ip(43), Chapter: ip(3)}}, nil)
	if err != nil || id == 0 {
		t.Fatalf("id=%d err=%v", id, err)
	}
	if pgCount(t, db, `SELECT count(*) FROM note_chunks WHERE id = $1 AND source = 'user'`, id) != 1 {
		t.Fatal("chunk source should be 'user'")
	}
	if pgCount(t, db, `SELECT count(*) FROM chunk_refs WHERE chunk_id = $1 AND source = 'user'`, id) != 1 {
		t.Fatal("ref source should be 'user'")
	}
}

func TestChunkRepo_ListByNote_ChunksWithTheirRefs(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	note := pgInsertNote(t, db, u, "n")

	tagged := pgInsertChunk(t, db, u, note, "tagged", nil)
	pgInsertRef(t, db, u, note, tagged, 43, ip(3), "auto")
	pgInsertRef(t, db, u, note, tagged, 44, ip(1), "user")
	pgInsertChunk(t, db, u, note, "untagged", nil)

	chunks, err := repo.ListByNote(note)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 2 || len(chunks[0].Refs) != 2 || len(chunks[1].Refs) != 0 {
		t.Fatalf("unexpected chunks: %+v", chunks)
	}
}

func TestChunkRepo_ReplaceRefs_KeepsUserRefs(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	note := pgInsertNote(t, db, u, "n")
	chunk := pgInsertChunk(t, db, u, note, "x", nil)
	pgInsertRef(t, db, u, note, chunk, 43, nil, "auto") // replaced
	pgInsertRef(t, db, u, note, chunk, 44, nil, "user") // kept

	if err := repo.ReplaceRefs(u, note, chunk, []verseRef{{BookID: ip(45)}}); err != nil {
		t.Fatal(err)
	}
	if pgCount(t, db, `SELECT count(*) FROM chunk_refs WHERE chunk_id = $1 AND book_id = 43`, chunk) != 0 {
		t.Error("old auto ref should be gone")
	}
	if pgCount(t, db, `SELECT count(*) FROM chunk_refs WHERE chunk_id = $1 AND book_id = 44 AND source = 'user'`, chunk) != 1 {
		t.Error("user ref should be kept")
	}
	if pgCount(t, db, `SELECT count(*) FROM chunk_refs WHERE chunk_id = $1 AND book_id = 45 AND source = 'auto'`, chunk) != 1 {
		t.Error("new auto ref should be inserted")
	}
}

func TestChunkRepo_DeleteRefs_OwnerOnly(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	note := pgInsertNote(t, db, owner, "n")
	chunk := pgInsertChunk(t, db, owner, note, "x", nil)
	pgInsertRef(t, db, owner, note, chunk, 43, ip(3), "auto")
	ref := verseRef{BookID: ip(43), Chapter: ip(3)}

	got, err := repo.DeleteRefs(context.Background(), other, note, ref)
	if err != nil || len(got) != 0 {
		t.Fatalf("other user: got=%v err=%v, want none deleted", got, err)
	}
	got, err = repo.DeleteRefs(context.Background(), owner, note, ref)
	if err != nil || len(got) != 1 || got[0].ChunkID != chunk {
		t.Fatalf("owner: got=%+v err=%v", got, err)
	}
}

func TestChunkRepo_FindReferences(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	o := pgInsertUser(t, db, "o")
	note := pgInsertNote(t, db, u, "mine")
	theirs := pgInsertNote(t, db, o, "theirs")

	far := pgInsertChunk(t, db, u, note, "far", vec(0, 1))
	close := pgInsertChunk(t, db, u, note, "close", vec(1, 0))
	outside := pgInsertChunk(t, db, u, note, "outside-range", vec(1, 0))
	other := pgInsertChunk(t, db, o, theirs, "other-user", vec(1, 0))
	pgInsertRef(t, db, u, note, far, 43, nil, "auto")
	pgInsertRef(t, db, u, note, close, 43, nil, "auto")
	pgInsertRef(t, db, u, note, outside, 1, nil, "auto")
	pgInsertRef(t, db, o, theirs, other, 43, nil, "auto")

	hits, err := repo.FindReferences(u, 43, 43, vec(1, 0), nil)
	if err != nil || len(hits) != 2 || hits[0].Content != "close" || hits[1].Content != "far" {
		t.Fatalf("by distance: hits=%+v err=%v", hits, err)
	}

	hits, err = repo.FindReferences(u, 44, 43, nil, nil) // reversed range is normalized; nil embedding = recency
	if err != nil || len(hits) != 2 {
		t.Fatalf("reversed range: hits=%+v err=%v", hits, err)
	}
}

func TestChunkRepo_CountByBooks_CountsChunksOnce(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	o := pgInsertUser(t, db, "o")
	note := pgInsertNote(t, db, u, "n")
	theirs := pgInsertNote(t, db, o, "theirs")

	two := pgInsertChunk(t, db, u, note, "two refs in range", nil)
	pgInsertRef(t, db, u, note, two, 43, nil, "auto")
	pgInsertRef(t, db, u, note, two, 44, nil, "auto")
	out := pgInsertChunk(t, db, u, note, "outside", nil)
	pgInsertRef(t, db, u, note, out, 66, nil, "auto")
	other := pgInsertChunk(t, db, o, theirs, "other user", nil)
	pgInsertRef(t, db, o, theirs, other, 43, nil, "auto")

	got, err := repo.CountByBooks(u, 43, 44)
	if err != nil || got != 1 {
		t.Fatalf("got=%d err=%v, want 1", got, err)
	}
}

func TestChunkRepo_SearchNoteIDs(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	o := pgInsertUser(t, db, "o")
	near := pgInsertNote(t, db, u, "near")
	far := pgInsertNote(t, db, u, "far")
	theirs := pgInsertNote(t, db, o, "theirs")
	nearChunk := pgInsertChunk(t, db, u, near, "x", vec(1, 0))
	pgInsertChunk(t, db, u, far, "x", vec(0, 1))
	pgInsertChunk(t, db, o, theirs, "x", vec(1, 0))
	pgInsertRef(t, db, u, near, nearChunk, 43, ip(3), "auto")

	q := vec(1, 0)
	got, err := repo.SearchNoteIDs(u, q, nil, nil, 0.5, 10, nil)
	if err != nil || len(got) != 1 || got[0] != near {
		t.Fatalf("maxDist 0.5: got=%v err=%v, want [near]", got, err)
	}
	got, _ = repo.SearchNoteIDs(u, q, nil, nil, 2, 10, nil)
	if len(got) != 2 || got[0] != near || got[1] != far {
		t.Fatalf("maxDist 2: got=%v, want [near far] and never the other user's note", got)
	}
	got, _ = repo.SearchNoteIDs(u, q, nil, nil, 2, 1, nil)
	if len(got) != 1 {
		t.Fatalf("limit 1: got=%v", got)
	}
	got, _ = repo.SearchNoteIDs(u, q, ip(43), ip(4), 2, 10, nil) // wrong chapter
	if len(got) != 0 {
		t.Fatalf("chapter filter: got=%v, want none", got)
	}
}

func TestChunkRepo_CountByBook_ExpandsRangesAndCountsNotesOnce(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	u := pgInsertUser(t, db, "u")
	o := pgInsertUser(t, db, "o")
	n1 := pgInsertNote(t, db, u, "n1")
	n2 := pgInsertNote(t, db, u, "n2")
	theirs := pgInsertNote(t, db, o, "theirs")

	c1 := pgInsertChunk(t, db, u, n1, "x", nil)
	c1b := pgInsertChunk(t, db, u, n1, "y", nil)
	c2 := pgInsertChunk(t, db, u, n2, "z", nil)
	ct := pgInsertChunk(t, db, o, theirs, "w", nil)
	// n1: a range spanning books 43-44, plus a second chunk in book 43 (still one note)
	if _, err := db.Exec(
		`INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, end_book_id) VALUES ($1, $2, $3, 43, 44)`,
		u, n1, c1,
	); err != nil {
		t.Fatal(err)
	}
	pgInsertRef(t, db, u, n1, c1b, 43, nil, "auto")
	pgInsertRef(t, db, u, n2, c2, 44, nil, "auto")
	pgInsertRef(t, db, o, theirs, ct, 43, nil, "auto")

	got, err := repo.CountByBook(context.Background(), u)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[int]int{}
	for _, c := range got {
		counts[c.BookID] = c.Count
	}
	if counts[43] != 1 || counts[44] != 2 || len(counts) != 2 {
		t.Fatalf("counts = %v, want book 43 -> 1 note, book 44 -> 2 notes", counts)
	}
}

func TestAccess_PublishedSourceNote_ReadableByAnyone(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)

	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	noteID := pgInsertNote(t, db, owner, "sermon.txt")
	pgLinkNote(t, db, noteID, pgInsertSource(t, db, owner, "jmac", "published"))

	for _, tc := range []struct {
		name   string
		caller int
	}{
		{"owner", owner},
		{"other user", other},
		{"anonymous", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.GetReadable(tc.caller, noteID)
			if err != nil {
				t.Fatalf("GetReadable: %v", err)
			}
			if got == nil {
				t.Errorf("readable = false, want true")
			}
		})
	}
}

func assertReadable(t *testing.T, repo *Repository, caller, noteID int, want bool) {
	t.Helper()
	got, err := repo.GetReadable(caller, noteID)
	if err != nil {
		t.Fatalf("GetReadable(%d, %d): %v", caller, noteID, err)
	}
	if (got != nil) != want {
		t.Errorf("GetReadable(caller=%d) readable = %v, want %v", caller, got != nil, want)
	}
}

func TestAccess_DraftSourceNote_ReadableOnlyByOwner(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	noteID := pgInsertNote(t, db, owner, "draft.txt")
	pgLinkNote(t, db, noteID, pgInsertSource(t, db, owner, "jmac", "draft"))

	assertReadable(t, repo, owner, noteID, true)
	assertReadable(t, repo, other, noteID, false)
	assertReadable(t, repo, 0, noteID, false)
}

func TestAccess_UnlinkedNote_StaysPrivateEvenIfOwnerHasPublishedSource(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	linked := pgInsertNote(t, db, owner, "linked.txt")
	unlinked := pgInsertNote(t, db, owner, "unlinked.txt")
	pgLinkNote(t, db, linked, pgInsertSource(t, db, owner, "jmac", "published"))

	assertReadable(t, repo, other, linked, true)
	assertReadable(t, repo, other, unlinked, false)
	assertReadable(t, repo, 0, unlinked, false)
}

func TestAccess_Unpublishing_HidesNotesAgain(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	noteID := pgInsertNote(t, db, owner, "n.txt")
	src := pgInsertSource(t, db, owner, "jmac", "published")
	pgLinkNote(t, db, noteID, src)
	assertReadable(t, repo, other, noteID, true)

	if _, err := db.Exec(`UPDATE public_source_notes SET published_at = NULL WHERE source_id = $1`, src); err != nil {
		t.Fatal(err)
	}
	assertReadable(t, repo, other, noteID, false)
	assertReadable(t, repo, 0, noteID, false)
	assertReadable(t, repo, owner, noteID, true)
}

// GetByID backs delete, process, re-ref and chunk creation, so it must stay
// owner-only even for notes in a published source.
func TestAccess_GetByID_StaysOwnerOnlyForPublishedNotes(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	noteID := pgInsertNote(t, db, owner, "n.txt")
	pgLinkNote(t, db, noteID, pgInsertSource(t, db, owner, "jmac", "published"))

	if got, err := repo.GetByID(other, noteID); err != nil || got != nil {
		t.Fatalf("other user: got=%+v err=%v, want nil,nil", got, err)
	}
	if got, err := repo.GetByID(owner, noteID); err != nil || got == nil {
		t.Fatalf("owner: got=%+v err=%v, want the note", got, err)
	}
}

func TestChunkRepo_FindReferences_SelectedSources(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")

	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	piper := pgInsertSource(t, db, owner, "piper", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	tag := func(userID, noteID int, content string) {
		c := pgInsertChunk(t, db, userID, noteID, content, vec(1, 0))
		pgInsertRef(t, db, userID, noteID, c, 43, nil, "auto")
	}
	jmacNote := pgInsertNote(t, db, owner, "jmac-note")
	piperNote := pgInsertNote(t, db, owner, "piper-note")
	draftNote := pgInsertNote(t, db, owner, "draft-note")
	privateNote := pgInsertNote(t, db, owner, "private-note")
	myNote := pgInsertNote(t, db, me, "my-note")
	pgLinkNote(t, db, jmacNote, jmac)
	pgLinkNote(t, db, piperNote, piper)
	pgLinkNote(t, db, draftNote, draft)
	tag(owner, jmacNote, "jmac")
	tag(owner, piperNote, "piper")
	tag(owner, draftNote, "draft")
	tag(owner, privateNote, "private")
	tag(me, myNote, "mine")

	cases := []struct {
		name    string
		caller  int
		sources []int
		want    string
	}{
		{"no sources: own notes only", me, nil, "mine"},
		{"one published source", me, []int{jmac}, "jmac,mine"},
		{"two published sources", me, []int{jmac, piper}, "jmac,mine,piper"},
		{"unselected sources stay out", me, []int{piper}, "mine,piper"},
		{"draft source is not readable by others", me, []int{draft}, "mine"},
		{"anonymous with a source", 0, []int{jmac}, "jmac"},
		{"anonymous with no sources", 0, nil, ""},
	}
	// both query paths: recency (nil embedding) and vector similarity
	for _, emb := range [][]float32{nil, vec(1, 0)} {
		for _, tc := range cases {
			name := tc.name + "/recency"
			if emb != nil {
				name = tc.name + "/vector"
			}
			t.Run(name, func(t *testing.T) {
				hits, err := repo.FindReferences(tc.caller, 43, 43, emb, tc.sources)
				if err != nil {
					t.Fatalf("FindReferences: %v", err)
				}
				if got := hitContents(hits); got != tc.want {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestChunkRepo_SearchNoteIDs_SelectedSources(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")

	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	piper := pgInsertSource(t, db, owner, "piper", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	names := map[int]string{}
	add := func(userID int, name string, sourceID int) {
		id := pgInsertNote(t, db, userID, name)
		if sourceID != 0 {
			pgLinkNote(t, db, id, sourceID)
		}
		pgInsertChunk(t, db, userID, id, name, vec(1, 0))
		names[id] = name
	}
	add(owner, "jmac", jmac)
	add(owner, "piper", piper)
	add(owner, "draft", draft)
	add(owner, "private", 0)
	add(me, "mine", 0)

	cases := []struct {
		name    string
		caller  int
		sources []int
		want    string
	}{
		{"no sources: own notes only", me, nil, "mine"},
		{"one published source", me, []int{jmac}, "jmac,mine"},
		{"two published sources", me, []int{jmac, piper}, "jmac,mine,piper"},
		{"unselected sources stay out", me, []int{piper}, "mine,piper"},
		{"draft source is not readable by others", me, []int{draft}, "mine"},
		{"anonymous with a source", 0, []int{jmac}, "jmac"},
		{"anonymous with no sources", 0, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ids, err := repo.SearchNoteIDs(tc.caller, vec(1, 0), nil, nil, 0.5, 10, tc.sources)
			if err != nil {
				t.Fatalf("SearchNoteIDs: %v", err)
			}
			var got []string
			for _, id := range ids {
				got = append(got, names[id])
			}
			sort.Strings(got)
			if s := strings.Join(got, ","); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}
}

func TestRepo_ListReadableByIDs(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")

	published := pgInsertSource(t, db, owner, "jmac", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	mk := func(userID int, name string, sourceID int) int {
		id := pgInsertNote(t, db, userID, name)
		if sourceID != 0 {
			pgLinkNote(t, db, id, sourceID)
		}
		return id
	}
	mine := mk(me, "mine", 0)
	pub := mk(owner, "public", published)
	dr := mk(owner, "draft", draft)
	priv := mk(owner, "private", 0)
	all := []int{mine, pub, dr, priv}

	for _, tc := range []struct {
		name   string
		caller int
		want   string
	}{
		{"me: own plus published", me, "mine,public"},
		{"anonymous: published only", 0, "public"},
		{"owner: all of their own", owner, "draft,private,public"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ListReadableByIDs(tc.caller, all)
			if err != nil {
				t.Fatalf("ListReadableByIDs: %v", err)
			}
			if s := sortedFilenames(got); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}

	t.Run("empty ids", func(t *testing.T) {
		if got, err := repo.ListReadableByIDs(me, nil); err != nil || got != nil {
			t.Fatalf("got=%v err=%v, want nil,nil", got, err)
		}
	})
}

func TestListWithSources(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")

	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	piper := pgInsertSource(t, db, owner, "piper", "published")
	wip := pgInsertSource(t, db, owner, "wip", "draft")

	pgInsertNote(t, db, me, "mine")
	pgLinkNote(t, db, pgInsertNote(t, db, owner, "jmac-note"), jmac)
	pgLinkNote(t, db, pgInsertNote(t, db, owner, "piper-note"), piper)
	pgLinkNote(t, db, pgInsertNote(t, db, owner, "wip-note"), wip)
	pgInsertNote(t, db, owner, "private")

	cases := []struct {
		name    string
		caller  int
		sources []int
		filter  NoteFilter
		want    string
	}{
		{"default: own notes only", me, nil, NoteFilter{}, "mine"},
		{"own plus one source", me, []int{jmac}, NoteFilter{}, "jmac-note,mine"},
		{"own plus two sources", me, []int{jmac, piper}, NoteFilter{}, "jmac-note,mine,piper-note"},
		{"unselected sources stay out", me, []int{piper}, NoteFilter{}, "mine,piper-note"},
		{"draft source hidden from others", me, []int{wip}, NoteFilter{}, "mine"},
		{"anonymous sees only selected sources", 0, []int{jmac}, NoteFilter{}, "jmac-note"},
		{"anonymous with no sources", 0, nil, NoteFilter{}, ""},
		{"owner sees all their own", owner, []int{wip}, NoteFilter{}, "jmac-note,piper-note,private,wip-note"},
		{"keyword filter applies to the mixed list", me, []int{jmac}, NoteFilter{Query: "note"}, "jmac-note"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ListWithSources(tc.caller, tc.sources, tc.filter)
			if err != nil {
				t.Fatalf("ListWithSources: %v", err)
			}
			if s := sortedFilenames(got); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}

	t.Run("each note says where it came from", func(t *testing.T) {
		got, err := repo.ListWithSources(me, []int{jmac}, NoteFilter{})
		if err != nil {
			t.Fatal(err)
		}
		labels := map[string]string{}
		for _, n := range got {
			if n.SourceName != nil {
				labels[n.Filename] = *n.SourceName
			} else {
				labels[n.Filename] = ""
			}
		}
		if want := "map[jmac-note:jmac mine:]"; fmt.Sprint(labels) != want {
			t.Errorf("got %v, want %s", labels, want)
		}
	})
}

func TestRepo_ListReadableByIDs_SaysWhereNotesCameFrom(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")

	mine := pgInsertNote(t, db, me, "mine")
	pub := pgInsertNote(t, db, owner, "jmac-note")
	pgLinkNote(t, db, pub, jmac)

	got, err := repo.ListReadableByIDs(me, []int{mine, pub})
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, n := range got {
		labels[n.Filename] = ""
		if n.SourceName != nil {
			labels[n.Filename] = *n.SourceName
		}
	}
	if want := "map[jmac-note:jmac mine:]"; fmt.Sprint(labels) != want {
		t.Errorf("got %v, want %s", labels, want)
	}
}

func TestListWithSources_NewestFirst(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")

	oldest := pgInsertNote(t, db, me, "oldest")
	middle := pgInsertNote(t, db, owner, "middle") // in the source: ordering spans both origins
	newest := pgInsertNote(t, db, me, "newest")
	pgLinkNote(t, db, middle, jmac)
	pgAge(t, db, oldest, 3)
	pgAge(t, db, middle, 2)
	pgAge(t, db, newest, 1)

	got, err := repo.ListWithSources(me, []int{jmac}, NoteFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if filenames(got) != "newest,middle,oldest" {
		t.Fatalf("got %q, want newest,middle,oldest", filenames(got))
	}
}

func TestListWithSources_Filters(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	wip := pgInsertSource(t, db, owner, "wip", "draft")

	mk := func(userID int, name string, sourceID, book, chapter int) int {
		id := pgInsertNote(t, db, userID, name)
		if sourceID != 0 {
			pgLinkNote(t, db, id, sourceID)
		}
		c := pgInsertChunk(t, db, userID, id, "x", nil)
		pgInsertRef(t, db, userID, id, c, book, ip(chapter), "auto")
		return id
	}
	mk(me, "my-john-three", 0, 43, 3)
	mk(me, "my-genesis", 0, 1, 1)
	mk(owner, "jmac-john-four", jmac, 43, 4)
	romans := mk(owner, "jmac-romans", jmac, 45, 5)
	mk(owner, "wip-john", wip, 43, 3) // draft source: must never show up for others
	if _, err := db.Exec(`UPDATE notes SET raw_text = 'saved by grace' WHERE id = $1`, romans); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		caller int
		filter NoteFilter
		want   string
	}{
		{"no filter", me, NoteFilter{}, "jmac-john-four,jmac-romans,my-genesis,my-john-three"},
		{"keyword in filename, any case", me, NoteFilter{Query: "JOHN"}, "jmac-john-four,my-john-three"},
		{"keyword in note text", me, NoteFilter{Query: "grace"}, "jmac-romans"},
		{"book", me, NoteFilter{BookID: ip(43)}, "jmac-john-four,my-john-three"},
		{"book and chapter", me, NoteFilter{BookID: ip(43), Chapter: ip(3)}, "my-john-three"},
		{"filters never widen access to a draft source", 0, NoteFilter{Query: "john"}, "jmac-john-four"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ListWithSources(tc.caller, []int{jmac, wip}, tc.filter)
			if err != nil {
				t.Fatalf("ListWithSources: %v", err)
			}
			if s := sortedFilenames(got); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}
}

func TestChunkRepo_FindReferences_SaysWhereHitsCameFrom(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")

	tag := func(userID, noteID int, content string) {
		c := pgInsertChunk(t, db, userID, noteID, content, vec(1, 0))
		pgInsertRef(t, db, userID, noteID, c, 43, nil, "auto")
	}
	mine := pgInsertNote(t, db, me, "my-note")
	pub := pgInsertNote(t, db, owner, "jmac-note")
	pgLinkNote(t, db, pub, jmac)
	tag(me, mine, "mine")
	tag(owner, pub, "jmac")

	for _, emb := range [][]float32{nil, vec(1, 0)} {
		name := "recency"
		if emb != nil {
			name = "vector"
		}
		t.Run(name, func(t *testing.T) {
			hits, err := repo.FindReferences(me, 43, 43, emb, []int{jmac})
			if err != nil {
				t.Fatal(err)
			}
			labels := map[string]string{}
			for _, h := range hits {
				labels[h.Content] = ""
				if h.SourceName != nil {
					labels[h.Content] = *h.SourceName
				}
			}
			if want := "map[jmac:jmac mine:]"; fmt.Sprint(labels) != want {
				t.Errorf("got %v, want %s", labels, want)
			}
		})
	}
}

func TestNoteInTwoSources_AppearsOnce(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	chunks := NewChunkRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	piper := pgInsertSource(t, db, owner, "piper", "published")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")

	note := pgInsertNote(t, db, owner, "shared")
	pgLinkNoteLive(t, db, note, piper)
	pgLinkNoteLive(t, db, note, jmac)
	c := pgInsertChunk(t, db, owner, note, "shared-chunk", vec(1, 0))
	pgInsertRef(t, db, owner, note, c, 43, nil, "auto")
	both := []int{piper, jmac}

	t.Run("list", func(t *testing.T) {
		got, err := repo.ListWithSources(me, both, NoteFilter{})
		if err != nil || len(got) != 1 {
			t.Fatalf("got %d notes err=%v, want 1", len(got), err)
		}
		if got[0].SourceName == nil || *got[0].SourceName != "jmac" {
			t.Errorf("SourceName = %v, want jmac (first alphabetically)", got[0].SourceName)
		}
	})
	t.Run("by ids", func(t *testing.T) {
		got, err := repo.ListReadableByIDs(me, []int{note})
		if err != nil || len(got) != 1 {
			t.Fatalf("got %d notes err=%v, want 1", len(got), err)
		}
	})
	for _, emb := range [][]float32{nil, vec(1, 0)} {
		t.Run(fmt.Sprintf("find references (embedding=%v)", emb != nil), func(t *testing.T) {
			hits, err := chunks.FindReferences(me, 43, 43, emb, both)
			if err != nil || len(hits) != 1 {
				t.Fatalf("got %d hits err=%v, want 1", len(hits), err)
			}
		})
	}
	t.Run("search", func(t *testing.T) {
		ids, err := chunks.SearchNoteIDs(me, vec(1, 0), nil, nil, 0.5, 10, both)
		if err != nil || len(ids) != 1 {
			t.Fatalf("got %v err=%v, want one id", ids, err)
		}
	})
}

func TestPendingNote_HiddenFromOthersUntilPublished(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	chunks := NewChunkRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	src := pgInsertSource(t, db, owner, "jmac", "published")

	live := pgInsertNote(t, db, owner, "live")
	pending := pgInsertNote(t, db, owner, "pending")
	pgLinkNoteLive(t, db, live, src)
	pgLinkNotePending(t, db, pending, src)
	for _, id := range []int{live, pending} {
		c := pgInsertChunk(t, db, owner, id, fmt.Sprint("chunk-", id), vec(1, 0))
		pgInsertRef(t, db, owner, id, c, 43, nil, "auto")
	}

	check := func(label string, wantOthers, wantOwner string) {
		t.Helper()
		got, err := repo.ListWithSources(me, []int{src}, NoteFilter{})
		if err != nil || sortedFilenames(got) != wantOthers {
			t.Errorf("%s: other user sees %q err=%v, want %q", label, sortedFilenames(got), err, wantOthers)
		}
		got, err = repo.ListWithSources(0, []int{src}, NoteFilter{})
		if err != nil || sortedFilenames(got) != wantOthers {
			t.Errorf("%s: anonymous sees %q err=%v, want %q", label, sortedFilenames(got), err, wantOthers)
		}
		got, err = repo.ListWithSources(owner, []int{src}, NoteFilter{})
		if err != nil || sortedFilenames(got) != wantOwner {
			t.Errorf("%s: owner sees %q err=%v, want %q", label, sortedFilenames(got), err, wantOwner)
		}
	}

	check("before publishing", "live", "live,pending")
	assertReadable(t, repo, me, pending, false)
	assertReadable(t, repo, 0, pending, false)
	assertReadable(t, repo, owner, pending, true)
	hits, err := chunks.FindReferences(me, 43, 43, nil, []int{src})
	if err != nil || len(hits) != 1 {
		t.Fatalf("find references: got %d hits err=%v, want only the live note's chunk", len(hits), err)
	}

	if _, err := db.Exec(
		`UPDATE public_source_notes SET published_at = now() WHERE source_id = $1 AND published_at IS NULL`, src,
	); err != nil {
		t.Fatal(err)
	}
	check("after publishing", "live,pending", "live,pending")
	assertReadable(t, repo, me, pending, true)
}

func TestSourceName_NeverShowsAPendingSource(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	staged := pgInsertSource(t, db, owner, "aaa-staged", "draft")
	live := pgInsertSource(t, db, owner, "piper", "published")

	note := pgInsertNote(t, db, owner, "n")
	pgLinkNotePending(t, db, note, staged) // sorts first, but readers must not see it
	pgLinkNoteLive(t, db, note, live)

	got, err := repo.ListWithSources(me, []int{live}, NoteFilter{})
	if err != nil || len(got) != 1 || got[0].SourceName == nil || *got[0].SourceName != "piper" {
		t.Fatalf("got %+v err=%v, want one note labeled piper", got, err)
	}
}

func TestChunkRepo_SearchSourceNoteIDs(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewChunkRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	wip := pgInsertSource(t, db, owner, "wip", "draft")

	names := map[int]string{}
	add := func(userID int, name string, sourceID int) {
		id := pgInsertNote(t, db, userID, name)
		if sourceID != 0 {
			pgLinkNote(t, db, id, sourceID)
		}
		pgInsertChunk(t, db, userID, id, name, vec(1, 0))
		names[id] = name
	}
	add(owner, "jmac", jmac)
	add(owner, "wip", wip) // pending: the source is a draft
	add(owner, "private", 0)
	add(me, "mine", 0)

	cases := []struct {
		name    string
		caller  int
		sources []int
		want    string
	}{
		{"own notes are left out", me, []int{jmac}, "jmac"},
		{"nothing selected means nothing", me, nil, ""},
		{"others never see pending notes", me, []int{wip}, ""},
		{"the owner sees their own pending notes", owner, []int{wip}, "wip"},
		{"the owner's unlinked notes are left out", owner, []int{jmac}, "jmac"},
		{"anonymous sees live notes only", 0, []int{jmac}, "jmac"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ids, err := repo.SearchSourceNoteIDs(tc.caller, vec(1, 0), nil, nil, 0.5, 10, tc.sources)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, id := range ids {
				got = append(got, names[id])
			}
			sort.Strings(got)
			if s := strings.Join(got, ","); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}
}

func TestGetReadable_SaysWhereTheNoteCameFrom(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	wip := pgInsertSource(t, db, owner, "wip", "draft")

	live := pgInsertNote(t, db, owner, "live")
	pending := pgInsertNote(t, db, owner, "pending")
	plain := pgInsertNote(t, db, owner, "plain")
	pgLinkNote(t, db, live, jmac)
	pgLinkNote(t, db, pending, wip)

	label := func(caller, id int) string {
		n, err := repo.GetReadable(caller, id)
		if err != nil {
			t.Fatal(err)
		}
		if n == nil {
			return "<hidden>"
		}
		if n.SourceName == nil {
			return ""
		}
		return *n.SourceName
	}
	for name, c := range map[string]struct {
		caller, note int
		want         string
	}{
		"a reader sees the source name":       {me, live, "jmac"},
		"anonymous sees the source name":      {0, live, "jmac"},
		"the owner sees their pending source": {owner, pending, "wip"},
		"a reader cannot see a pending note":  {me, pending, "<hidden>"},
		"a note in no source has no name":     {owner, plain, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := label(c.caller, c.note); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestNotesList_FlagsPendingNotesForTheirOwnerOnly(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	wip := pgInsertSource(t, db, owner, "wip", "draft")

	live := pgInsertNote(t, db, owner, "live")       // live only
	waiting := pgInsertNote(t, db, owner, "waiting") // pending only
	both := pgInsertNote(t, db, owner, "both")       // live in one source, pending in another
	pgInsertNote(t, db, owner, "plain")              // in no source
	pgLinkNote(t, db, live, jmac)
	pgLinkNote(t, db, waiting, wip)
	pgLinkNote(t, db, both, jmac)
	pgLinkNote(t, db, both, wip)
	ids := []int{live, waiting, both}

	flagged := func(notes []Note, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, n := range notes {
			if n.Pending {
				out = append(out, n.Filename)
			}
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}

	for name, c := range map[string]struct {
		got  string
		want string
	}{
		"list, owner":                {flagged(repo.ListWithSources(owner, []int{jmac, wip}, NoteFilter{})), "both,waiting"},
		"list, other user":           {flagged(repo.ListWithSources(me, []int{jmac, wip}, NoteFilter{})), ""},
		"list, anonymous":            {flagged(repo.ListWithSources(0, []int{jmac}, NoteFilter{})), ""},
		"search results, owner":      {flagged(repo.ListReadableByIDs(owner, ids)), "both,waiting"},
		"search results, other user": {flagged(repo.ListReadableByIDs(me, ids)), ""},
	} {
		t.Run(name, func(t *testing.T) {
			if c.got != c.want {
				t.Errorf("flagged %q, want %q", c.got, c.want)
			}
		})
	}
}
