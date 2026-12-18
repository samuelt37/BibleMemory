package notes

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/samuelt37/BibleMemory/internal/auth"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

// ---- shared fixtures -------------------------------------------------------

var (
	noteListCols = []string{"id", "user_id", "filename", "source_type", "r2_key", "mime_type", "file_size", "status", "created_at", "updated_at", "source_name"}
	noteCols     = []string{"id", "user_id", "filename", "source_type", "r2_key", "mime_type", "file_size", "raw_text", "status", "created_at", "updated_at"}
	refCols      = []string{"chunk_id", "source", "book_id", "chapter", "verse_start", "end_book_id", "end_chapter", "verse_end"}

	fixedNow = time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
)

const testUser = 9

func johnNoteRow() []driver.Value {
	return []driver.Value{int64(1), int64(testUser), "John Note", "text", nil, nil, nil, "For God so loved the world", "ready", fixedNow, fixedNow, "Test Source"}
}

// newTestRouter builds a router backed by a FakeDB scripted with steps.
func newTestRouter(t *testing.T, steps ...testutil.Step) (http.Handler, *testutil.FakeDB) {
	t.Helper()
	db, fdb := testutil.NewDB(t, steps...)

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	h.RegisterPublicRoutes(r)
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
	rec := call(r, http.MethodGet, "/public/notes", "", testUser)

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	fdb.AssertAllUsed(t)
}

func TestHandler_List_DBErrorReturns500(t *testing.T) {
	r, _ := newTestRouter(t, testutil.Step{Err: errors.New("db down")})
	rec := call(r, http.MethodGet, "/public/notes", "", testUser)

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
		r, fdb := newTestRouter(t,
			testutil.Step{Cols: noteCols}, // owner lookup: nothing
			testutil.Step{Cols: noteCols}, // readable lookup: nothing
		)
		rec := call(r, http.MethodDelete, "/notes/1/refs", `{"bookId":43}`, testUser)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d, want 404", rec.Code)
		}
		fdb.AssertAllUsed(t)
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
		{http.MethodPost, "/notes"},
		{http.MethodGet, "/notes/counts-by-book"},
		{http.MethodGet, "/notes/1/download"},
		{http.MethodDelete, "/notes/1"},
		{http.MethodPost, "/notes/text"},
		{http.MethodPost, "/notes/1/rereference"},
		{http.MethodPost, "/notes/1/chunks"},
		{http.MethodDelete, "/notes/1/refs"},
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

func TestHandler_List_SourceParam_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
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

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterPublicRoutes(r)

	list := func(t *testing.T, query string) []Note {
		t.Helper()
		rec := call(r, http.MethodGet, "/public/notes"+query, "", me)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var got []Note
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	cases := []struct{ name, query, want string }{
		{"no param: own notes only", "", "mine"},
		{"one source", fmt.Sprintf("?source=%d", jmac), "jmac-note,mine"},
		{"two sources", fmt.Sprintf("?source=%d,%d", jmac, piper), "jmac-note,mine,piper-note"},
		{"repeated id", fmt.Sprintf("?source=%d,%d", jmac, jmac), "jmac-note,mine"},
		{"junk tokens are ignored", fmt.Sprintf("?source=abc,,%d", jmac), "jmac-note,mine"},
		{"someone else's draft stays hidden", fmt.Sprintf("?source=%d", wip), "mine"},
		{"unknown id", "?source=999999", "mine"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if s := sortedFilenames(list(t, tc.query)); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}

	t.Run("notes say where they came from", func(t *testing.T) {
		labels := map[string]string{}
		for _, n := range list(t, fmt.Sprintf("?source=%d", jmac)) {
			labels[n.Filename] = ""
			if n.SourceName != nil {
				labels[n.Filename] = *n.SourceName
			}
		}
		if want := "map[jmac-note:jmac mine:]"; fmt.Sprint(labels) != want {
			t.Errorf("got %v, want %s", labels, want)
		}
	})
}

func TestHandler_PublicGet_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")

	published := pgInsertSource(t, db, owner, "jmac", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	pub := pgInsertNote(t, db, owner, "public-note")
	pgLinkNote(t, db, pub, published)
	dr := pgInsertNote(t, db, owner, "draft-note")
	pgLinkNote(t, db, dr, draft)
	priv := pgInsertNote(t, db, owner, "private-note")

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterPublicRoutes(r)

	get := func(caller, noteID int) *httptest.ResponseRecorder {
		return call(r, http.MethodGet, fmt.Sprintf("/public/notes/%d", noteID), "", caller)
	}

	cases := []struct {
		name   string
		caller int
		noteID int
		want   int
	}{
		{"anonymous reads a published note", 0, pub, http.StatusOK},
		{"other user reads a published note", other, pub, http.StatusOK},
		{"owner reads their published note", owner, pub, http.StatusOK},
		{"anonymous cannot read a draft note", 0, dr, http.StatusNotFound},
		{"other user cannot read a draft note", other, dr, http.StatusNotFound},
		{"owner reads their draft note", owner, dr, http.StatusOK},
		{"anonymous cannot read a private note", 0, priv, http.StatusNotFound},
		{"other user cannot read a private note", other, priv, http.StatusNotFound},
		{"unknown id", 0, 999999, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := get(tc.caller, tc.noteID); rec.Code != tc.want {
				t.Fatalf("status=%d, want %d", rec.Code, tc.want)
			}
		})
	}

	t.Run("non-numeric id is rejected", func(t *testing.T) {
		rec := call(r, http.MethodGet, "/public/notes/abc", "", 0)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
	})

	t.Run("readOnly follows ownership", func(t *testing.T) {
		for _, tc := range []struct {
			caller int
			want   bool
		}{{0, true}, {other, true}, {owner, false}} {
			var body struct {
				Filename string `json:"filename"`
				ReadOnly bool   `json:"readOnly"`
			}
			rec := get(tc.caller, pub)
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("caller %d: decode: %v (status %d)", tc.caller, err, rec.Code)
			}
			if body.Filename != "public-note" || body.ReadOnly != tc.want {
				t.Errorf("caller %d: got %+v, want readOnly=%v", tc.caller, body, tc.want)
			}
		}
	})
}

func TestHandler_PublicListChunks_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")

	published := pgInsertSource(t, db, owner, "jmac", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	mk := func(name string, sourceID int) int {
		id := pgInsertNote(t, db, owner, name)
		if sourceID != 0 {
			pgLinkNote(t, db, id, sourceID)
		}
		c := pgInsertChunk(t, db, owner, id, name+" chunk", nil)
		pgInsertRef(t, db, owner, id, c, 43, ip(3), "auto")
		return id
	}
	pub := mk("public-note", published)
	dr := mk("draft-note", draft)
	priv := mk("private-note", 0)

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterPublicRoutes(r)

	get := func(caller, noteID int) *httptest.ResponseRecorder {
		return call(r, http.MethodGet, fmt.Sprintf("/public/notes/%d/chunks", noteID), "", caller)
	}

	cases := []struct {
		name   string
		caller int
		noteID int
		want   int
	}{
		{"anonymous reads a published note's chunks", 0, pub, http.StatusOK},
		{"other user reads a published note's chunks", other, pub, http.StatusOK},
		{"anonymous cannot read a draft note's chunks", 0, dr, http.StatusNotFound},
		{"other user cannot read a draft note's chunks", other, dr, http.StatusNotFound},
		{"owner reads their draft note's chunks", owner, dr, http.StatusOK},
		{"anonymous cannot read a private note's chunks", 0, priv, http.StatusNotFound},
		{"other user cannot read a private note's chunks", other, priv, http.StatusNotFound},
		{"unknown id", 0, 999999, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := get(tc.caller, tc.noteID); rec.Code != tc.want {
				t.Fatalf("status=%d, want %d", rec.Code, tc.want)
			}
		})
	}

	t.Run("non-numeric id is rejected", func(t *testing.T) {
		if rec := call(r, http.MethodGet, "/public/notes/abc/chunks", "", 0); rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
	})

	t.Run("returns the chunks with their refs", func(t *testing.T) {
		rec := get(0, pub)
		var chunks []Chunk
		if err := json.NewDecoder(rec.Body).Decode(&chunks); err != nil {
			t.Fatalf("decode: %v (status %d)", err, rec.Code)
		}
		if len(chunks) != 1 || chunks[0].Content != "public-note chunk" || len(chunks[0].Refs) != 1 {
			t.Fatalf("unexpected chunks: %+v", chunks)
		}
	})
}

func TestHandler_PublicMedia_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	published := pgInsertSource(t, db, owner, "jmac", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	mk := func(name, key, mime string, sourceID int) int {
		id := pgInsertNote(t, db, owner, name)
		if key != "" {
			if _, err := db.Exec(`UPDATE notes SET r2_key = $2, mime_type = $3 WHERE id = $1`, id, key, mime); err != nil {
				t.Fatal(err)
			}
		}
		if sourceID != 0 {
			pgLinkNote(t, db, id, sourceID)
		}
		return id
	}
	video := mk("video", "users/1/video.mp4", "video/mp4", published)
	image := mk("image", "users/1/pic.png", "image/png", published)
	pdf := mk("pdf", "users/1/doc.pdf", "application/pdf", published)
	text := mk("text", "", "", published)
	draftVideo := mk("draft-video", "users/1/draft.mp4", "video/mp4", draft)
	privVideo := mk("private-video", "users/1/private.mp4", "video/mp4", 0)

	svc := NewService(NewRepository(db), NewChunkRepository(db), nil, nil)
	var signed []string
	var lastTTL time.Duration
	svc.presignGet = func(_ context.Context, key string, ttl time.Duration) (string, error) {
		signed = append(signed, key)
		lastTTL = ttl
		return "https://signed.example/" + key, nil
	}
	r := chi.NewRouter()
	NewHandler(svc).RegisterPublicRoutes(r)

	get := func(caller, noteID int) *httptest.ResponseRecorder {
		return call(r, http.MethodGet, fmt.Sprintf("/public/notes/%d/media", noteID), "", caller)
	}

	cases := []struct {
		name   string
		caller int
		noteID int
		want   int
	}{
		{"anonymous gets a published video", 0, video, http.StatusOK},
		{"other user gets a published image", other, image, http.StatusOK},
		{"a published pdf has no media", 0, pdf, http.StatusNoContent},
		{"a published text note has no media", 0, text, http.StatusNoContent},
		{"anonymous cannot get a draft note's media", 0, draftVideo, http.StatusNotFound},
		{"other user cannot get a draft note's media", other, draftVideo, http.StatusNotFound},
		{"owner gets their draft note's media", owner, draftVideo, http.StatusOK},
		{"anonymous cannot get a private note's media", 0, privVideo, http.StatusNotFound},
		{"other user cannot get a private note's media", other, privVideo, http.StatusNotFound},
		{"unknown id", 0, 999999, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := get(tc.caller, tc.noteID); rec.Code != tc.want {
				t.Fatalf("status=%d, want %d", rec.Code, tc.want)
			}
		})
	}

	t.Run("non-numeric id is rejected", func(t *testing.T) {
		if rec := call(r, http.MethodGet, "/public/notes/abc/media", "", 0); rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
	})

	t.Run("returns the type and the signed url", func(t *testing.T) {
		for _, tc := range []struct {
			noteID   int
			wantType string
			wantURL  string
		}{
			{video, "video", "https://signed.example/users/1/video.mp4"},
			{image, "image", "https://signed.example/users/1/pic.png"},
		} {
			rec := get(0, tc.noteID)
			var m NoteMedia
			if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
				t.Fatalf("decode: %v (status %d)", err, rec.Code)
			}
			if m.Type != tc.wantType || m.URL != tc.wantURL {
				t.Errorf("got %+v, want type=%s url=%s", m, tc.wantType, tc.wantURL)
			}
		}
	})

	t.Run("hidden notes are never signed", func(t *testing.T) {
		signed = nil
		for _, caller := range []int{0, other} {
			get(caller, draftVideo)
			get(caller, privVideo)
		}
		if len(signed) != 0 {
			t.Fatalf("signed keys for hidden notes: %v", signed)
		}
	})

	t.Run("signed urls are short-lived", func(t *testing.T) {
		lastTTL = 0
		get(0, video)
		if lastTTL <= 0 || lastTTL > time.Hour {
			t.Fatalf("ttl=%s, want a short expiry (> 0 and <= 1h)", lastTTL)
		}
	})
}

func TestHandler_PublicList_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")

	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	wip := pgInsertSource(t, db, owner, "wip", "draft")

	pgInsertNote(t, db, me, "mine")
	pgLinkNote(t, db, pgInsertNote(t, db, owner, "jmac-note"), jmac)
	pgLinkNote(t, db, pgInsertNote(t, db, owner, "wip-note"), wip)
	pgInsertNote(t, db, owner, "private")

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterPublicRoutes(r)

	list := func(t *testing.T, caller int, query string) []Note {
		t.Helper()
		rec := call(r, http.MethodGet, "/public/notes"+query, "", caller)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200 body=%s", rec.Code, rec.Body.String())
		}
		var got []Note
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	src := func(id int) string { return fmt.Sprintf("?source=%d", id) }

	cases := []struct {
		name   string
		caller int
		query  string
		want   string
	}{
		{"anonymous with a source", 0, src(jmac), "jmac-note"},
		{"anonymous with no source sees nothing", 0, "", ""},
		{"anonymous cannot select a draft source", 0, src(wip), ""},
		{"signed in: own plus the source", me, src(jmac), "jmac-note,mine"},
		{"signed in: no source means own only", me, "", "mine"},
		{"signed in: draft source stays hidden", me, src(wip), "mine"},
		{"owner sees their own draft source", owner, src(wip), "jmac-note,private,wip-note"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if s := sortedFilenames(list(t, tc.caller, tc.query)); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}

	// where each note came from, and whether the caller may edit it
	describe := func(t *testing.T, caller int, query string) string {
		labels := map[string]string{}
		for _, n := range list(t, caller, query) {
			origin := "private"
			if n.SourceName != nil {
				origin = *n.SourceName
			}
			labels[n.Filename] = fmt.Sprintf("%s/%v", origin, n.ReadOnly)
		}
		return fmt.Sprint(labels)
	}
	t.Run("labels and readOnly per note", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			caller int
			want   string
		}{
			{"anonymous", 0, "map[jmac-note:jmac/true]"},
			{"signed in", me, "map[jmac-note:jmac/true mine:private/false]"},
			{"owner", owner, "map[jmac-note:jmac/false private:private/false wip-note:wip/false]"},
		} {
			if got := describe(t, tc.caller, src(jmac)); got != tc.want {
				t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
			}
		}
	})
}

func TestHandler_Delete_NonOwner_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	published := pgInsertSource(t, db, owner, "jmac", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	pub := pgInsertNote(t, db, owner, "public-note")
	pgLinkNote(t, db, pub, published)
	dr := pgInsertNote(t, db, owner, "draft-note")
	pgLinkNote(t, db, dr, draft)
	priv := pgInsertNote(t, db, owner, "private-note")
	mine := pgInsertNote(t, db, other, "other-own-note")

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterRoutes(r)

	del := func(caller, noteID int) *httptest.ResponseRecorder {
		return call(r, http.MethodDelete, fmt.Sprintf("/notes/%d", noteID), "", caller)
	}
	exists := func(id int) bool {
		return pgCount(t, db, `SELECT count(*) FROM notes WHERE id = $1`, id) == 1
	}

	for _, tc := range []struct {
		name   string
		noteID int
		want   int
	}{
		{"non-owner cannot delete a published note", pub, http.StatusForbidden},
		{"non-owner gets 404 for a draft note", dr, http.StatusNotFound},
		{"non-owner gets 404 for a private note", priv, http.StatusNotFound},
		{"unknown id", 999999, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rec := del(other, tc.noteID); rec.Code != tc.want {
				t.Fatalf("status=%d, want %d", rec.Code, tc.want)
			}
		})
	}

	t.Run("refused deletes leave every note in place", func(t *testing.T) {
		for name, id := range map[string]int{"public": pub, "draft": dr, "private": priv} {
			if !exists(id) {
				t.Errorf("%s note was deleted by a non-owner", name)
			}
		}
	})

	t.Run("owners can still delete their own notes", func(t *testing.T) {
		for name, tc := range map[string]struct{ caller, noteID int }{
			"published note": {owner, pub},
			"other's own":    {other, mine},
		} {
			if rec := del(tc.caller, tc.noteID); rec.Code != http.StatusOK {
				t.Errorf("%s: status=%d, want 200", name, rec.Code)
			}
			if exists(tc.noteID) {
				t.Errorf("%s still exists after delete", name)
			}
		}
	})
}

func TestHandler_Mutations_NonOwner_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	other := pgInsertUser(t, db, "other")
	published := pgInsertSource(t, db, owner, "jmac", "published")
	draft := pgInsertSource(t, db, owner, "wip", "draft")

	pub := pgInsertNote(t, db, owner, "public-note")
	pgLinkNote(t, db, pub, published)
	dr := pgInsertNote(t, db, owner, "draft-note")
	pgLinkNote(t, db, dr, draft)
	priv := pgInsertNote(t, db, owner, "private-note")

	h := NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil))
	r := chi.NewRouter()
	h.RegisterRoutes(r)

	routes := []struct {
		name, method, path, body string
	}{
		{"create chunk", http.MethodPost, "/notes/%d/chunks", `{"content":"hello","refs":[{"bookId":43}]}`},
		{"delete reference", http.MethodDelete, "/notes/%d/refs", `{"bookId":43}`},
		{"re-reference", http.MethodPost, "/notes/%d/rereference", ``},
	}
	cases := []struct {
		name   string
		noteID int
		want   int
	}{
		{"published note is forbidden", pub, http.StatusForbidden},
		{"draft note is not found", dr, http.StatusNotFound},
		{"private note is not found", priv, http.StatusNotFound},
		{"unknown id is not found", 999999, http.StatusNotFound},
	}
	for _, rt := range routes {
		for _, tc := range cases {
			t.Run(rt.name+"/"+tc.name, func(t *testing.T) {
				rec := call(r, rt.method, fmt.Sprintf(rt.path, tc.noteID), rt.body, other)
				if rec.Code != tc.want {
					t.Fatalf("status=%d, want %d", rec.Code, tc.want)
				}
			})
		}
	}

	t.Run("refused calls change nothing", func(t *testing.T) {
		if n := pgCount(t, db, `SELECT count(*) FROM note_chunks`); n != 0 {
			t.Fatalf("note_chunks has %d rows, want 0", n)
		}
	})
}

func TestHandler_PublicList_OnlySources(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	pgInsertNote(t, db, me, "mine")
	pgLinkNote(t, db, pgInsertNote(t, db, owner, "jmac-note"), jmac)

	r := chi.NewRouter()
	NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil)).RegisterPublicRoutes(r)

	list := func(query string) string {
		req := httptest.NewRequest(http.MethodGet, "/public/notes?"+query, nil)
		req = req.WithContext(auth.WithUserID(req.Context(), me))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d", query, rec.Code)
		}
		var notes []struct {
			Filename string `json:"filename"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&notes); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, n := range notes {
			names = append(names, n.Filename)
		}
		sort.Strings(names)
		return strings.Join(names, ",")
	}

	id := fmt.Sprint(jmac)
	for query, want := range map[string]string{
		"source=" + id:                      "jmac-note,mine",
		"source=" + id + "&only=sources":    "jmac-note",
		"only=sources":                      "",
		"source=" + id + "&only=everything": "jmac-note,mine", // only the exact value counts
	} {
		if got := list(query); got != want {
			t.Errorf("?%s: got %q, want %q", query, got, want)
		}
	}
}

func TestHandler_PublicGet_IncludesSourceName(t *testing.T) {
	db := testutil.NewPG(t)
	owner := pgInsertUser(t, db, "owner")
	me := pgInsertUser(t, db, "me")
	jmac := pgInsertSource(t, db, owner, "jmac", "published")
	live := pgInsertNote(t, db, owner, "live")
	pgLinkNote(t, db, live, jmac)
	mine := pgInsertNote(t, db, me, "mine")

	r := chi.NewRouter()
	NewHandler(NewService(NewRepository(db), NewChunkRepository(db), nil, nil)).RegisterPublicRoutes(r)

	get := func(id int) *string {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/public/notes/%d", id), nil)
		req = req.WithContext(auth.WithUserID(req.Context(), me))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("note %d: status=%d", id, rec.Code)
		}
		var body struct {
			SourceName *string `json:"sourceName"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return body.SourceName
	}

	if got := get(live); got == nil || *got != "jmac" {
		t.Errorf("source note: got %v, want jmac", got)
	}
	if got := get(mine); got != nil {
		t.Errorf("private note: got %q, want none", *got)
	}
}
