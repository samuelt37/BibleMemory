package summary

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/notes"
	"github.com/samuelt37/BibleMemory/internal/scripture"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func TestHandler_CheckSummary_SourceIDsInJSONReachRetrieval_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	pgExec(t, db, `INSERT INTO bible_verses (translation, testament, book_order, book, chapter, verse, text)
		VALUES ('KJV', 'NT', 43, 'John', 3, 16, 'For God so loved the world')`)

	owner := pgID(t, db, `INSERT INTO users (clerk_user_id) VALUES ('owner') RETURNING id`)
	jmac := pgID(t, db, `INSERT INTO public_sources (name, owner_user_id, status) VALUES ('jmac', $1, 'published') RETURNING id`, owner)
	wip := pgID(t, db, `INSERT INTO public_sources (name, owner_user_id, status) VALUES ('wip', $1, 'draft') RETURNING id`, owner)
	for name, src := range map[string]int{"jmac": jmac, "wip": wip} {
		noteID := pgID(t, db, `INSERT INTO notes (user_id, filename) VALUES ($1, $2) RETURNING id`, owner, name)
		pgExec(t, db, `INSERT INTO public_source_notes (source_id, note_id, published_at)
			SELECT id, $2, CASE WHEN status = 'published' THEN now() END
			FROM public_sources WHERE id = $1`, src, noteID)
		chunkID := pgID(t, db, `INSERT INTO note_chunks (note_id, user_id, content) VALUES ($1, $2, $3) RETURNING id`, noteID, owner, "CHUNK-"+name)
		pgExec(t, db, `INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, chapter) VALUES ($1, $2, $3, 43, 3)`, owner, noteID, chunkID)
	}

	svc := NewService(scripture.NewRepository(db), notes.NewChunkRepository(db))
	var prompt string
	svc.generate = func(_ context.Context, body map[string]any) (string, error) {
		prompt = body["contents"].([]map[string]any)[0]["parts"].([]map[string]string)[0]["text"]
		return `[{"accuracy":7,"feedback":"ok"}]`, nil
	}
	h := NewHandler(svc)

	post := func(t *testing.T, sourceID int) {
		t.Helper()
		prompt = ""
		body := fmt.Sprintf(`{"scripture":{"translation":"KJV","ranges":[{"start":{"book":43,"chapter":3,"verse":16},"end":{"book":43,"chapter":3,"verse":16}}]},"answers":["God loved the world"],"sourceIds":[%d]}`, sourceID)
		rec := httptest.NewRecorder()
		h.CheckSummary(rec, httptest.NewRequest(http.MethodPost, "/check", strings.NewReader(body))) // anonymous
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	t.Run("anonymous request with a published source id", func(t *testing.T) {
		post(t, jmac)
		if !strings.Contains(prompt, "CHUNK-jmac") {
			t.Errorf("grader did not see the public source's note")
		}
	})
	t.Run("anonymous request with a draft source id", func(t *testing.T) {
		post(t, wip)
		if strings.Contains(prompt, "CHUNK-wip") {
			t.Errorf("grader saw a draft source's note")
		}
	})
}
