package session

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/samuelt37/BibleMemory/internal/auth"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func withAuth(req *http.Request, userID int) *http.Request {
	return req.WithContext(auth.WithUserID(req.Context(), userID))
}

func TestSessionServiceAndRepository(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	rangesJSON := `[{"startBookId":43,"startChapter":3,"startVerse":16,"endBookId":43,"endChapter":3,"endVerse":17}]`
	sessionCols := []string{"id", "user_id", "ranges", "bookmarked", "created_at"}

	db, fdb := testutil.NewDB(t,
		testutil.Step{
			Cols: sessionCols,
			Rows: [][]driver.Value{{int64(10), int64(7), []byte(rangesJSON), false, now}},
		},
		testutil.Step{
			Cols: sessionCols,
			Rows: [][]driver.Value{{int64(10), int64(7), []byte(rangesJSON), true, now}},
		},
		testutil.Step{
			Cols: sessionCols,
			Rows: [][]driver.Value{{int64(10), int64(7), []byte(rangesJSON), true, now}},
		},
		testutil.Step{}, // SetBookmarked
		testutil.Step{}, // Delete
	)

	svc := NewService(NewRepository(db))
	v16, v17 := 16, 17
	saved, err := svc.SaveSession(7, []ScriptureRange{{
		StartBookID: 43, StartChapter: 3, StartVerse: &v16,
		EndBookID: 43, EndChapter: 3, EndVerse: &v17,
	}})
	if err != nil || saved.ID != 10 || saved.Bookmarked || len(saved.Ranges) != 1 {
		t.Fatalf("SaveSession got (%+v, %v)", saved, err)
	}

	hist, err := svc.GetHistory(7)
	if err != nil || len(hist) != 1 {
		t.Fatalf("GetHistory got (%+v, %v)", hist, err)
	}
	if gotLimit := fdb.Queries[1].Args[1]; gotLimit != int64(20) {
		t.Fatalf("expected history limit 20, got %v", gotLimit)
	}

	bm, err := svc.GetBookmarks(7)
	if err != nil || len(bm) != 1 || !bm[0].Bookmarked {
		t.Fatalf("GetBookmarks got (%+v, %v)", bm, err)
	}

	if err := svc.ToggleBookmark(7, 10, true); err != nil {
		t.Fatalf("ToggleBookmark failed: %v", err)
	}
	if err := svc.DeleteSession(7, 10); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
}

func TestSessionHandler(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	rangesJSON := `[{"startBookId":1,"startChapter":1,"startVerse":null,"endBookId":1,"endChapter":1,"endVerse":null}]`
	sessionCols := []string{"id", "user_id", "ranges", "bookmarked", "created_at"}

	t.Run("unauthorized requests return 401", func(t *testing.T) {
		db, _ := testutil.NewDB(t)

		h := NewHandler(NewService(NewRepository(db)))
		r := chi.NewRouter()
		h.RegisterRoutes(r)

		endpoints := []struct{ method, path, body string }{
			{http.MethodPost, "/sessions", `{"ranges":[]}`},
			{http.MethodGet, "/sessions/history", ""},
			{http.MethodGet, "/sessions/bookmarks", ""},
			{http.MethodPatch, "/sessions/1/bookmark", `{"bookmarked":true}`},
			{http.MethodDelete, "/sessions/1", ""},
		}
		for _, ep := range endpoints {
			req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s status = %d, want 401", ep.method, ep.path, rec.Code)
			}
		}
	})

	t.Run("authorized endpoints succeed and validate input", func(t *testing.T) {
		db, _ := testutil.NewDB(t,
			testutil.Step{
				Cols: sessionCols,
				Rows: [][]driver.Value{{int64(1), int64(3), []byte(rangesJSON), false, now}},
			},
			testutil.Step{
				Cols: sessionCols,
				Rows: [][]driver.Value{{int64(1), int64(3), []byte(rangesJSON), false, now}},
			},
			testutil.Step{
				Cols: sessionCols,
				Rows: [][]driver.Value{{int64(1), int64(3), []byte(rangesJSON), true, now}},
			},
			testutil.Step{}, // ToggleBookmark
			testutil.Step{}, // Delete
		)

		h := NewHandler(NewService(NewRepository(db)))
		r := chi.NewRouter()
		h.RegisterRoutes(r)

		// Bad JSON on Save
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader("{bad")), 3))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad JSON Save status = %d, want 400", rec.Code)
		}

		// Valid Save
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(`{"ranges":`+rangesJSON+`}`)), 3))
		if rec.Code != http.StatusOK {
			t.Fatalf("Save status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		var s Session
		if err := json.NewDecoder(rec.Body).Decode(&s); err != nil || s.ID != 1 {
			t.Fatalf("unexpected Save response: %+v, err=%v", s, err)
		}

		// History
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodGet, "/sessions/history", nil), 3))
		if rec.Code != http.StatusOK {
			t.Fatalf("History status = %d, want 200", rec.Code)
		}

		// Bookmarks
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodGet, "/sessions/bookmarks", nil), 3))
		if rec.Code != http.StatusOK {
			t.Fatalf("Bookmarks status = %d, want 200", rec.Code)
		}

		// ToggleBookmark bad id & bad JSON
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodPatch, "/sessions/abc/bookmark", strings.NewReader(`{"bookmarked":true}`)), 3))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad id ToggleBookmark status = %d, want 400", rec.Code)
		}
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodPatch, "/sessions/1/bookmark", strings.NewReader(`{bad`)), 3))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad body ToggleBookmark status = %d, want 400", rec.Code)
		}

		// Valid ToggleBookmark
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodPatch, "/sessions/1/bookmark", strings.NewReader(`{"bookmarked":true}`)), 3))
		if rec.Code != http.StatusOK {
			t.Fatalf("ToggleBookmark status = %d, want 200", rec.Code)
		}

		// Delete bad id & valid
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodDelete, "/sessions/xyz", nil), 3))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("bad id Delete status = %d, want 400", rec.Code)
		}
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodDelete, "/sessions/1", nil), 3))
		if rec.Code != http.StatusOK {
			t.Fatalf("Delete status = %d, want 200", rec.Code)
		}
	})
}
