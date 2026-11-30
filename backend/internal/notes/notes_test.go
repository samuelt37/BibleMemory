package notes

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/samuelt37/BibleMemory/internal/auth"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

// ---- shared fixtures -------------------------------------------------------

var (
	noteListCols = []string{"id", "user_id", "filename", "source_type", "r2_key", "mime_type", "file_size", "status", "created_at", "updated_at"}
	noteCols     = []string{"id", "user_id", "filename", "source_type", "r2_key", "mime_type", "file_size", "raw_text", "status", "created_at", "updated_at"}
	chunkCols    = []string{"id", "note_id", "content", "start_seconds", "refs"}
	refCols      = []string{"chunk_id", "source", "book_id", "chapter", "verse_start", "end_book_id", "end_chapter", "verse_end"}

	fixedNow = time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
)

const testUser = 9

func johnNoteRow() []driver.Value {
	return []driver.Value{int64(1), int64(testUser), "John Note", "text", nil, nil, nil, "For God so loved the world", "ready", fixedNow, fixedNow}
}

// newTestRouter builds a router backed by a FakeDB scripted with steps.
func newTestRouter(t *testing.T, steps ...testutil.Step) (http.Handler, *testutil.FakeDB) {
	t.Helper()
	db, fdb := testutil.NewDB(t, steps...)

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	return r, fdb
}

func withAuth(req *http.Request, userID int) *http.Request {
	return req.WithContext(auth.WithUserID(req.Context(), userID))
}

// call sends a request. userID == 0 means unauthenticated.
func call(r http.Handler, method, path, body string, userID int) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if userID != 0 {
		req = withAuth(req, userID)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// ---- one test per endpoint -------------------------------------------------

func TestHandler_List_EmptyReturnsArray(t *testing.T) {
	r, fdb := newTestRouter(t, testutil.Step{Cols: noteListCols})
	rec := call(r, http.MethodGet, "/notes", "", testUser)

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	fdb.AssertAllUsed(t)
}

func TestHandler_List_DBErrorReturns500(t *testing.T) {
	r, _ := newTestRouter(t, testutil.Step{Err: errors.New("db down")})
	rec := call(r, http.MethodGet, "/notes", "", testUser)

	if rec.Code != http.StatusInternalServerError { // adjust if you map errors differently
		t.Fatalf("status=%d, want 500", rec.Code)
	}
}

func TestHandler_CountsByBook(t *testing.T) {
	r, _ := newTestRouter(t, testutil.Step{
		Cols: []string{"book_id", "count"},
		Rows: [][]driver.Value{{int64(43), int64(2)}},
	})
	rec := call(r, http.MethodGet, "/notes/counts-by-book", "", testUser)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var counts map[string]int
	if err := json.NewDecoder(rec.Body).Decode(&counts); err != nil || counts["43"] != 2 {
		t.Fatalf("counts=%+v err=%v", counts, err)
	}
}

func TestHandler_Get(t *testing.T) {
	t.Run("missing note returns 404", func(t *testing.T) {
		r, _ := newTestRouter(t, testutil.Step{Cols: noteCols})
		if rec := call(r, http.MethodGet, "/notes/99", "", testUser); rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d, want 404", rec.Code)
		}
	})

	t.Run("found returns 200", func(t *testing.T) {
		r, _ := newTestRouter(t, testutil.Step{Cols: noteCols, Rows: [][]driver.Value{johnNoteRow()}})
		if rec := call(r, http.MethodGet, "/notes/1", "", testUser); rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200", rec.Code)
		}
	})

	t.Run("non-numeric id is rejected before hitting the DB", func(t *testing.T) {
		r, fdb := newTestRouter(t) // no steps: any query would error
		rec := call(r, http.MethodGet, "/notes/abc", "", testUser)
		if rec.Code != http.StatusBadRequest { // adjust: could be 404 in your router
			t.Fatalf("status=%d, want 400", rec.Code)
		}
		fdb.AssertAllUsed(t)
	})
}

func TestHandler_ListChunks(t *testing.T) {
	refsJSON := `[{"id":11,"bookId":43,"chapter":3,"verseStart":16,"verseEnd":16,"source":"auto","quotes":["loved the world"]}]`
	r, fdb := newTestRouter(t,
		testutil.Step{Cols: noteCols, Rows: [][]driver.Value{johnNoteRow()}},
		testutil.Step{Cols: chunkCols, Rows: [][]driver.Value{
			{int64(100), int64(1), "For God so loved the world", nil, []byte(refsJSON)},
		}},
	)
	rec := call(r, http.MethodGet, "/notes/1/chunks", "", testUser)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var chunks []Chunk
	if err := json.NewDecoder(rec.Body).Decode(&chunks); err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 || len(chunks[0].Refs) != 1 {
		t.Fatalf("unexpected chunks: %+v", chunks)
	}
	fdb.AssertAllUsed(t)
}

func TestHandler_CreateChunk_Validation(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"blank content", `{"content":" ","refs":[{"bookId":1}]}`},
		{"ref missing bookId", `{"content":"hello","refs":[{}]}`},
		{"malformed JSON", `{"content":`},
		{"empty body", ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, fdb := newTestRouter(t) // validation must fail before any DB call
			rec := call(r, http.MethodPost, "/notes/1/chunks", tc.body, testUser)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400", rec.Code)
			}
			fdb.AssertAllUsed(t)
		})
	}
}

func TestHandler_DeleteRef(t *testing.T) {
	t.Run("empty body returns 400", func(t *testing.T) {
		r, _ := newTestRouter(t)
		if rec := call(r, http.MethodDelete, "/notes/1/refs", `{}`, testUser); rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
	})

	t.Run("valid ref returns 200", func(t *testing.T) {
		r, fdb := newTestRouter(t,
			testutil.Step{Cols: noteCols, Rows: [][]driver.Value{johnNoteRow()}},
			testutil.Step{Cols: refCols, Rows: [][]driver.Value{
				{int64(100), "auto", int64(43), int64(3), int64(16), nil, nil, nil},
			}},
		)
		rec := call(r, http.MethodDelete, "/notes/1/refs", `{"bookId":43,"chapter":3,"verseStart":16}`, testUser)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		fdb.AssertAllUsed(t)
	})

	t.Run("note not found returns 404", func(t *testing.T) {
		r, _ := newTestRouter(t, testutil.Step{Cols: noteCols})
		rec := call(r, http.MethodDelete, "/notes/1/refs", `{"bookId":43}`, testUser)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d, want 404", rec.Code)
		}
	})
}

func TestHandler_VideoUploadURL_Validation(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"non-video type", `{"filename":"doc.txt","contentType":"text/plain","size":10}`, http.StatusUnsupportedMediaType},
		{"zero size", `{"filename":"v.mp4","contentType":"video/mp4","size":0}`, http.StatusRequestEntityTooLarge},
		{"negative size", `{"filename":"v.mp4","contentType":"video/mp4","size":-1}`, http.StatusRequestEntityTooLarge}, // adjust
		{"malformed JSON", `{`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newTestRouter(t)
			rec := call(r, http.MethodPost, "/notes/video/upload-url", tc.body, testUser)
			if rec.Code != tc.want {
				t.Fatalf("status=%d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestHandler_CreateText_Validation(t *testing.T) {
	r, fdb := newTestRouter(t)
	rec := call(r, http.MethodPost, "/notes/text", `{}`, testUser)
	if rec.Code != http.StatusBadRequest { // adjust to your validation rules
		t.Fatalf("status=%d, want 400", rec.Code)
	}
	fdb.AssertAllUsed(t)
}

// ---- auth, as a table so a failing route is obvious ------------------------

func TestHandler_RequiresAuth(t *testing.T) {
	routes := []struct{ method, path string }{
		{http.MethodGet, "/notes"},
		{http.MethodGet, "/notes/counts-by-book"},
		{http.MethodGet, "/notes/1"},
		{http.MethodGet, "/notes/1/chunks"},
		{http.MethodPost, "/notes/text"},
		{http.MethodPost, "/notes/1/chunks"},
		{http.MethodDelete, "/notes/1/refs"},
		{http.MethodGet, "/notes/1/media"},
		{http.MethodPost, "/notes/video/upload-url"},
	}
	for _, rt := range routes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			r, _ := newTestRouter(t)
			if rec := call(r, rt.method, rt.path, "", 0); rec.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d, want 401", rec.Code)
			}
		})
	}
}
