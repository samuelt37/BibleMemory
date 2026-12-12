package publicsource

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/samuelt37/BibleMemory/internal/auth"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

var sourceCols = []string{"id", "name", "status"}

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

func TestHandler_ListSources_AnonymousReturns200(t *testing.T) {
	r, fdb := newTestRouter(t, testutil.Step{
		Cols: sourceCols,
		Rows: [][]driver.Value{{int64(1), "jmac", "published"}},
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
			{int64(1), "jmac", "published"},
			{int64(2), "wip", "draft"},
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
	insertSource(t, db, owner, "jmac", "published")
	insertSource(t, db, owner, "wip", "draft")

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
