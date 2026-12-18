package publicsource

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/samuelt37/BibleMemory/internal/auth"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

var sourceCols = []string{"id", "name", "status", "owned", "pending_count"}

func newTestRouter(t *testing.T, steps ...testutil.Step) (http.Handler, *testutil.FakeDB) {
	t.Helper()
	db, fdb := testutil.NewDB(t, steps...)

	h := NewHandler(NewService(NewRepository(db)))
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	return r, fdb
}

// getSources sends GET /public/sources. userID == 0 means anonymous.
func getSources(r http.Handler, userID int) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/public/sources", nil)
	if userID != 0 {
		req = req.WithContext(auth.WithUserID(req.Context(), userID))
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func hxRouter(db *sql.DB) http.Handler {
	r := chi.NewRouter()
	NewHandler(NewService(NewRepository(db))).RegisterProtectedRoutes(r)
	return r
}

func TestHandler_ListSources_AnonymousReturns200(t *testing.T) {
	r, fdb := newTestRouter(t, testutil.Step{
		Cols: sourceCols,
		Rows: [][]driver.Value{{int64(1), "jmac", "published", false, int64(0)}},
	})
	rec := getSources(r, 0)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200 (anonymous must not get 401)", rec.Code)
	}
	var got []PublicSource
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "jmac" || got[0].Status != "published" {
		t.Fatalf("unexpected body: %+v", got)
	}
	fdb.AssertAllUsed(t)
}

func TestHandler_ListSources_SignedInUserAlsoReturns200(t *testing.T) {
	r, _ := newTestRouter(t, testutil.Step{
		Cols: sourceCols,
		Rows: [][]driver.Value{
			{int64(1), "jmac", "published", false, int64(0)},
			{int64(2), "wip", "draft", true, int64(2)},
		},
	})
	rec := getSources(r, 9)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var got []PublicSource
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil || len(got) != 2 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if got[0].Owned || got[1].Owned != true || got[1].PendingCount != 2 {
		t.Errorf("owned and pendingCount should come through: %+v", got)
	}
}

func TestHandler_ListSources_EmptyReturnsArray(t *testing.T) {
	r, _ := newTestRouter(t, testutil.Step{Cols: sourceCols})
	rec := getSources(r, 0)

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("status=%d body=%q, want 200 and []", rec.Code, rec.Body.String())
	}
}

func TestHandler_ListSources_DBErrorReturns500(t *testing.T) {
	r, _ := newTestRouter(t, testutil.Step{Err: errors.New("db down")})
	if rec := getSources(r, 0); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d, want 500", rec.Code)
	}
}

func TestHandler_ListSources_PassesCallerThrough_RealDB(t *testing.T) {
	db := testutil.NewPG(t)
	owner := insertUser(t, db, "owner")
	jmac := insertSource(t, db, owner, "jmac", "published")
	tsLive(t, db, tsNote(t, db, owner, "n"), jmac)
	insertSource(t, db, owner, "wip", "draft") // no notes: owner-only

	r := chi.NewRouter()
	NewHandler(NewService(NewRepository(db))).RegisterRoutes(r)

	for _, tc := range []struct {
		name   string
		caller int
		want   string
	}{
		{"anonymous sees published only", 0, "jmac:published"},
		{"owner also sees their draft", owner, "jmac:published,wip:draft"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := getSources(r, tc.caller)
			var got []PublicSource
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if s := summarize(got); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}
}

// hxDo sends a request; userID 0 means no user in the context.
func hxDo(r http.Handler, method, path, body string, userID int) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if userID != 0 {
		req = req.WithContext(auth.WithUserID(req.Context(), userID))
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func hxWant(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status=%d body=%q, want %d", rec.Code, rec.Body.String(), code)
	}
}

func TestHandler_SourceWrites_RequireAUser(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/public/sources", `{"name":"x"}`},
		{"POST", "/public/sources/1/publish", ""},
		{"POST", "/public/sources/1/unpublish", ""},
		{"GET", "/notes/1/sources", ""},
		{"PUT", "/notes/1/sources", `{"sourceIds":[]}`},
		{"GET", "/me/permissions", ""},
	} {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			hxWant(t, hxDo(r, c.method, c.path, c.body, 0), http.StatusUnauthorized)
		})
	}
}

func TestHandler_CreateSource(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	owner := tsPublisher(t, db, "owner")

	rec := hxDo(r, "POST", "/public/sources", `{"name":"  Piper  "}`, owner)
	hxWant(t, rec, http.StatusCreated)
	var got PublicSource
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.ID == 0 || got.Name != "Piper" || got.Status != "draft" || !got.Owned {
		t.Fatalf("got %+v, want a trimmed, owned draft with an id", got)
	}

	for name, body := range map[string]string{
		"blank name":   `{"name":"   "}`,
		"missing name": `{}`,
		"not json":     `not json`,
		"too long":     `{"name":"` + strings.Repeat("x", 101) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			hxWant(t, hxDo(r, "POST", "/public/sources", body, owner), http.StatusBadRequest)
		})
	}
	if n := tsCount(t, db, `SELECT count(*) FROM public_sources`); n != 1 {
		t.Errorf("%d sources exist, want only the valid one", n)
	}
}

func TestHandler_PublishSource(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	owner := tsPublisher(t, db, "owner")
	other := tsPublisher(t, db, "other")
	src := tsSource(t, db, owner, "jmac")
	tsPending(t, db, tsNote(t, db, owner, "n"), src)
	path := fmt.Sprintf("/public/sources/%d/publish", src)

	hxWant(t, hxDo(r, "POST", path, "", other), http.StatusForbidden)
	hxWant(t, hxDo(r, "POST", "/public/sources/999999/publish", "", owner), http.StatusNotFound)
	hxWant(t, hxDo(r, "POST", "/public/sources/abc/publish", "", owner), http.StatusBadRequest)
	if tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE published_at IS NOT NULL`) != 0 {
		t.Fatal("failed requests must publish nothing")
	}

	for _, want := range []int{1, 0} { // publishing again publishes nothing new
		rec := hxDo(r, "POST", path, "", owner)
		hxWant(t, rec, http.StatusOK)
		var out struct {
			Published int `json:"published"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil || out.Published != want {
			t.Fatalf("published=%d err=%v, want %d", out.Published, err, want)
		}
	}
}

func TestHandler_Permissions(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	plain := tsUser(t, db, "plain")
	allowed := tsPublisher(t, db, "allowed")

	hxWant(t, hxDo(r, "GET", "/me/permissions", "", 0), http.StatusUnauthorized)

	for name, c := range map[string]struct {
		user int
		want bool
	}{
		"without permission": {plain, false},
		"with permission":    {allowed, true},
	} {
		t.Run(name, func(t *testing.T) {
			rec := hxDo(r, "GET", "/me/permissions", "", c.user)
			hxWant(t, rec, http.StatusOK)
			var got struct {
				CanPublish bool `json:"canPublish"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil || got.CanPublish != c.want {
				t.Errorf("got %+v err=%v, want canPublish=%v", got, err, c.want)
			}
		})
	}
}

func TestHandler_UnpublishSource(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	owner := tsPublisher(t, db, "owner")
	other := tsPublisher(t, db, "other")
	src := tsSource(t, db, owner, "jmac")
	tsLive(t, db, tsNote(t, db, owner, "n"), src)
	path := fmt.Sprintf("/public/sources/%d/unpublish", src)

	hxWant(t, hxDo(r, "POST", path, "", other), http.StatusForbidden)
	hxWant(t, hxDo(r, "POST", "/public/sources/999999/unpublish", "", owner), http.StatusNotFound)
	if tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE published_at IS NOT NULL`) != 1 {
		t.Fatal("failed requests must not unpublish")
	}
	hxWant(t, hxDo(r, "POST", path, "", owner), http.StatusNoContent)
	if tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE published_at IS NOT NULL`) != 0 {
		t.Error("the note should be pending again")
	}
}

func TestHandler_GetNoteSources(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	owner := tsPublisher(t, db, "owner")
	other := tsPublisher(t, db, "other")
	note := tsNote(t, db, owner, "n")
	a := tsSource(t, db, owner, "a")
	tsSource(t, db, owner, "b")
	tsPending(t, db, note, a)
	path := fmt.Sprintf("/notes/%d/sources", note)

	rec := hxDo(r, "GET", path, "", owner)
	hxWant(t, rec, http.StatusOK)
	var got []NoteSource
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil || len(got) != 2 {
		t.Fatalf("got %+v err=%v, want two sources", got, err)
	}
	if got[0].Name != "a" || !got[0].Selected || got[1].Name != "b" || got[1].Selected {
		t.Errorf("got %+v, want a selected and b not", got)
	}
	hxWant(t, hxDo(r, "GET", path, "", other), http.StatusNotFound)
}

func TestHandler_PutNoteSources(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	owner := tsPublisher(t, db, "owner")
	other := tsPublisher(t, db, "other")
	note := tsNote(t, db, owner, "n")
	a := tsSource(t, db, owner, "a")
	b := tsSource(t, db, owner, "b")
	theirs := tsSource(t, db, other, "theirs")
	path := fmt.Sprintf("/notes/%d/sources", note)
	links := func() int {
		return tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE note_id = $1`, note)
	}
	body := func(ids ...int) string {
		if ids == nil {
			ids = []int{}
		}
		b, _ := json.Marshal(map[string][]int{"sourceIds": ids})
		return string(b)
	}

	for _, again := range []bool{false, true} { // repeating must change nothing
		hxWant(t, hxDo(r, "PUT", path, body(a, b), owner), http.StatusNoContent)
		if links() != 2 {
			t.Fatalf("again=%v: %d links, want 2", again, links())
		}
	}

	for name, c := range map[string]struct {
		body string
		user int
		want int
	}{
		"not json":              {`nope`, owner, http.StatusBadRequest},
		"missing sourceIds":     {`{}`, owner, http.StatusBadRequest},
		"wrong type":            {`{"sourceIds":"a"}`, owner, http.StatusBadRequest},
		"someone else's note":   {body(theirs), other, http.StatusNotFound},
		"someone else's source": {body(a, theirs), owner, http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			hxWant(t, hxDo(r, "PUT", path, c.body, c.user), c.want)
			if links() != 2 {
				t.Errorf("a rejected request changed the links: %d, want 2", links())
			}
		})
	}

	hxWant(t, hxDo(r, "PUT", path, body(), owner), http.StatusNoContent) // explicit empty list removes all
	if links() != 0 {
		t.Errorf("%d links left, want 0", links())
	}
}

func TestHandler_WithoutPermission(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	plain := tsUser(t, db, "plain") // can_publish_sources stays false
	src := tsSource(t, db, plain, "old")
	live := tsNote(t, db, plain, "live")
	pending := tsNote(t, db, plain, "pending")
	tsLive(t, db, live, src)
	tsPending(t, db, pending, src)
	count := func(q string, args ...any) int { return tsCount(t, db, q, args...) }

	t.Run("cannot create a source", func(t *testing.T) {
		hxWant(t, hxDo(r, "POST", "/public/sources", `{"name":"x"}`, plain), http.StatusForbidden)
		if n := count(`SELECT count(*) FROM public_sources`); n != 1 {
			t.Errorf("%d sources, want 1", n)
		}
	})
	t.Run("cannot publish", func(t *testing.T) {
		hxWant(t, hxDo(r, "POST", fmt.Sprintf("/public/sources/%d/publish", src), "", plain), http.StatusForbidden)
		if n := count(`SELECT count(*) FROM public_source_notes WHERE published_at IS NULL`); n != 1 {
			t.Errorf("%d pending, want 1", n)
		}
	})
	t.Run("cannot add a note to a source", func(t *testing.T) {
		path := fmt.Sprintf("/notes/%d/sources", pending)
		hxWant(t, hxDo(r, "PUT", path, fmt.Sprintf(`{"sourceIds":[%d]}`, src), plain), http.StatusForbidden)
	})
	t.Run("can still read", func(t *testing.T) {
		hxWant(t, hxDo(r, "GET", fmt.Sprintf("/notes/%d/sources", live), "", plain), http.StatusOK)
	})
	t.Run("can still unpublish", func(t *testing.T) {
		hxWant(t, hxDo(r, "POST", fmt.Sprintf("/public/sources/%d/unpublish", src), "", plain), http.StatusNoContent)
		if n := count(`SELECT count(*) FROM public_source_notes WHERE published_at IS NOT NULL`); n != 0 {
			t.Errorf("%d still live, want 0", n)
		}
	})
	t.Run("can still remove a note from every source", func(t *testing.T) {
		path := fmt.Sprintf("/notes/%d/sources", live)
		hxWant(t, hxDo(r, "PUT", path, `{"sourceIds":[]}`, plain), http.StatusNoContent)
		if n := count(`SELECT count(*) FROM public_source_notes WHERE note_id = $1`, live); n != 0 {
			t.Errorf("%d links, want 0", n)
		}
	})
}

func TestHandler_DeleteSource(t *testing.T) {
	db := testutil.NewPG(t)
	r := hxRouter(db)
	owner := tsUser(t, db, "owner")
	other := tsPublisher(t, db, "other")
	src := tsSource(t, db, owner, "jmac")
	tsLive(t, db, tsNote(t, db, owner, "n"), src)
	path := fmt.Sprintf("/public/sources/%d", src)

	hxWant(t, hxDo(r, "DELETE", path, "", 0), http.StatusUnauthorized)
	hxWant(t, hxDo(r, "DELETE", path, "", other), http.StatusForbidden)
	hxWant(t, hxDo(r, "DELETE", "/public/sources/999999", "", owner), http.StatusNotFound)
	hxWant(t, hxDo(r, "DELETE", "/public/sources/abc", "", owner), http.StatusBadRequest)
	if tsCount(t, db, `SELECT count(*) FROM public_sources`) != 1 {
		t.Fatal("failed requests must delete nothing")
	}

	hxWant(t, hxDo(r, "DELETE", path, "", owner), http.StatusNoContent)
	if tsCount(t, db, `SELECT count(*) FROM public_sources`) != 0 {
		t.Error("the source should be gone")
	}
	if tsCount(t, db, `SELECT count(*) FROM notes`) != 1 {
		t.Error("the note must survive")
	}
}
