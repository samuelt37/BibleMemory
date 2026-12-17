package summary

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/notes"
	"github.com/samuelt37/BibleMemory/internal/scripture"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func pgID(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var id int
	if err := db.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return id
}

func pgExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

func TestCheckSummary_RetrievesFromSelectedSources_RealDB(t *testing.T) {
	db := testutil.NewPG(t)

	pgExec(t, db, `INSERT INTO bible_verses (translation, testament, book_order, book, chapter, verse, text)
		VALUES ('KJV', 'NT', 43, 'John', 3, 16, 'For God so loved the world')`)

	owner := pgID(t, db, `INSERT INTO users (clerk_user_id) VALUES ('owner') RETURNING id`)
	me := pgID(t, db, `INSERT INTO users (clerk_user_id) VALUES ('me') RETURNING id`)
	jmac := pgID(t, db, `INSERT INTO public_sources (name, owner_user_id, status) VALUES ('jmac', $1, 'published') RETURNING id`, owner)
	wip := pgID(t, db, `INSERT INTO public_sources (name, owner_user_id, status) VALUES ('wip', $1, 'draft') RETURNING id`, owner)

	// one note per origin, each with one chunk tagged John 3
	addNote := func(userID int, name string, sourceID int) {
		noteID := pgID(t, db, `INSERT INTO notes (user_id, filename) VALUES ($1, $2) RETURNING id`, userID, name)
		if sourceID != 0 {
			pgExec(t, db, `INSERT INTO public_source_notes (source_id, note_id, published_at)
				SELECT id, $2, CASE WHEN status = 'published' THEN now() END
				FROM public_sources WHERE id = $1`, sourceID, noteID)
		}
		chunkID := pgID(t, db, `INSERT INTO note_chunks (note_id, user_id, content) VALUES ($1, $2, $3) RETURNING id`,
			noteID, userID, "CHUNK-"+name)
		pgExec(t, db, `INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, chapter) VALUES ($1, $2, $3, 43, 3)`,
			userID, noteID, chunkID)
	}
	addNote(me, "mine", 0)
	addNote(owner, "jmac", jmac)
	addNote(owner, "wip", wip)
	addNote(owner, "private", 0)

	svc := NewService(scripture.NewRepository(db), notes.NewChunkRepository(db))
	var prompt string
	svc.generate = func(_ context.Context, body map[string]any) (string, error) {
		prompt = body["contents"].([]map[string]any)[0]["parts"].([]map[string]string)[0]["text"]
		return `[{"accuracy":7,"feedback":"ok"}]`, nil
	}

	three, sixteen := 3, 16
	retrieved := func(t *testing.T, caller int, sources []int) string {
		t.Helper()
		prompt = ""
		ref := scripture.Reference{Book: 43, Chapter: &three, Verse: &sixteen}
		req := Request{
			Scripture: scripture.Query{
				Translation: "KJV",
				Ranges:      []scripture.Range{{Start: ref, End: &ref}},
			},
			Answers:   []string{"God loved the world"},
			SourceIDs: sources,
		}
		if _, err := svc.CheckSummary(context.Background(), req, caller); err != nil {
			t.Fatalf("CheckSummary: %v", err)
		}
		var found []string
		for _, name := range []string{"mine", "jmac", "wip", "private"} {
			if strings.Contains(prompt, "CHUNK-"+name) {
				found = append(found, name)
			}
		}
		sort.Strings(found)
		return strings.Join(found, ",")
	}

	cases := []struct {
		name    string
		caller  int
		sources []int
		want    string
	}{
		{"anonymous, no sources", 0, nil, ""},
		{"anonymous, published source", 0, []int{jmac}, "jmac"},
		{"anonymous, draft source", 0, []int{wip}, ""},
		{"signed in, own notes only", me, nil, "mine"},
		{"signed in, plus a published source", me, []int{jmac}, "jmac,mine"},
		{"signed in, draft source stays hidden", me, []int{wip}, "mine"},
		{"owner, own draft source", owner, []int{wip}, "jmac,private,wip"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := retrieved(t, tc.caller, tc.sources); got != tc.want {
				t.Errorf("grader saw notes %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckSummary_NotesSayWhereTheyCameFrom_RealDB(t *testing.T) {
	db := testutil.NewPG(t)

	pgExec(t, db, `INSERT INTO bible_verses (translation, testament, book_order, book, chapter, verse, text)
		VALUES ('KJV', 'NT', 43, 'John', 3, 16, 'For God so loved the world')`)

	owner := pgID(t, db, `INSERT INTO users (clerk_user_id) VALUES ('owner') RETURNING id`)
	me := pgID(t, db, `INSERT INTO users (clerk_user_id) VALUES ('me') RETURNING id`)
	jmac := pgID(t, db, `INSERT INTO public_sources (name, owner_user_id, status) VALUES ('jmac', $1, 'published') RETURNING id`, owner)

	addNote := func(userID int, name string, sourceID int) int {
		noteID := pgID(t, db, `INSERT INTO notes (user_id, filename) VALUES ($1, $2) RETURNING id`, userID, name)
		if sourceID != 0 {
			pgExec(t, db, `INSERT INTO public_source_notes (source_id, note_id, published_at)
				SELECT id, $2, CASE WHEN status = 'published' THEN now() END
				FROM public_sources WHERE id = $1`, sourceID, noteID)
		}
		chunkID := pgID(t, db, `INSERT INTO note_chunks (note_id, user_id, content) VALUES ($1, $2, $3) RETURNING id`,
			noteID, userID, "chunk of "+name)
		pgExec(t, db, `INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, chapter) VALUES ($1, $2, $3, 43, 3)`,
			userID, noteID, chunkID)
		return noteID
	}
	mine := addNote(me, "my-note", 0)
	pub := addNote(owner, "jmac-note", jmac)

	svc := NewService(scripture.NewRepository(db), notes.NewChunkRepository(db))
	svc.generate = func(_ context.Context, _ map[string]any) (string, error) {
		// the grader says it used both notes
		return fmt.Sprintf(`[{"accuracy":7,"feedback":"ok","notesUsed":[{"id":%d,"noteQuote":"a"},{"id":%d,"noteQuote":"b"}]}]`, mine, pub), nil
	}

	three, sixteen := 3, 16
	ref := scripture.Reference{Book: 43, Chapter: &three, Verse: &sixteen}
	req := Request{
		Scripture: scripture.Query{Translation: "KJV", Ranges: []scripture.Range{{Start: ref, End: &ref}}},
		Answers:   []string{"God loved the world"},
		SourceIDs: []int{jmac},
	}
	results, err := svc.CheckSummary(context.Background(), req, me)
	if err != nil || len(results) != 1 {
		t.Fatalf("results=%v err=%v", results, err)
	}

	labels := map[string]string{}
	for _, n := range results[0].Notes {
		labels[n.Title] = ""
		if n.SourceName != nil {
			labels[n.Title] = *n.SourceName
		}
	}
	if want := "map[jmac-note:jmac my-note:]"; fmt.Sprint(labels) != want {
		t.Errorf("got %v, want %s", labels, want)
	}
}
