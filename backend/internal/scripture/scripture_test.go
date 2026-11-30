package scripture

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func intPtr(v int) *int { return &v }

func TestBuildRangeCondition(t *testing.T) {
	t.Run("book-only range", func(t *testing.T) {
		param := 1
		args := []any{"KJV"}
		cond := buildRangeCondition(Reference{Book: 1}, Reference{Book: 2}, &param, &args)
		if !strings.Contains(cond, "book_order >= $2") || !strings.Contains(cond, "book_order <= $3") {
			t.Fatalf("unexpected condition: %s", cond)
		}
		if len(args) != 3 || args[1] != 1 || args[2] != 2 {
			t.Fatalf("unexpected args: %v", args)
		}
	})

	t.Run("chapter-only range", func(t *testing.T) {
		param := 1
		args := []any{"KJV"}
		cond := buildRangeCondition(
			Reference{Book: 43, Chapter: intPtr(3)},
			Reference{Book: 43, Chapter: intPtr(4)},
			&param,
			&args,
		)
		if !strings.Contains(cond, "chapter >= $3") || !strings.Contains(cond, "chapter <= $5") {
			t.Fatalf("unexpected condition: %s", cond)
		}
		if len(args) != 5 {
			t.Fatalf("expected 5 args, got %v", args)
		}
	})

	t.Run("verse-level range", func(t *testing.T) {
		param := 1
		args := []any{"KJV"}
		cond := buildRangeCondition(
			Reference{Book: 43, Chapter: intPtr(3), Verse: intPtr(16)},
			Reference{Book: 43, Chapter: intPtr(3), Verse: intPtr(18)},
			&param,
			&args,
		)
		if !strings.Contains(cond, "verse >= $4") || !strings.Contains(cond, "verse <= $7") {
			t.Fatalf("unexpected condition: %s", cond)
		}
		if len(args) != 7 {
			t.Fatalf("expected 7 args, got %v", args)
		}
	})
}

func TestServiceValidationAndSuccess(t *testing.T) {
	invalidCases := []struct {
		name    string
		query   Query
		wantErr string
	}{
		{
			name:    "empty ranges",
			query:   Query{Translation: "KJV"},
			wantErr: "Must have at least a book",
		},
		{
			name:    "non-positive book",
			query:   Query{Ranges: []Range{{Start: Reference{Book: 0}}}},
			wantErr: "book is required",
		},
		{
			name:    "non-positive chapter",
			query:   Query{Ranges: []Range{{Start: Reference{Book: 1, Chapter: intPtr(0)}}}},
			wantErr: "chapter must be greater than 0",
		},
		{
			name:    "non-positive verse",
			query:   Query{Ranges: []Range{{Start: Reference{Book: 1, Chapter: intPtr(1), Verse: intPtr(-1)}}}},
			wantErr: "verse must be greater than 0",
		},
		{
			name:    "verse without chapter",
			query:   Query{Ranges: []Range{{Start: Reference{Book: 1, Verse: intPtr(2)}}}},
			wantErr: "Cannot have verse without chapter",
		},
		{
			name: "invalid end reference",
			query: Query{Ranges: []Range{{
				Start: Reference{Book: 1, Chapter: intPtr(1)},
				End:   &Reference{Book: 0, Chapter: intPtr(1)},
			}}},
			wantErr: "book is required",
		},
		{
			name: "start book greater than end book",
			query: Query{Ranges: []Range{{
				Start: Reference{Book: 5},
				End:   &Reference{Book: 2},
			}}},
			wantErr: "book range invalid",
		},
		{
			name: "mismatched chapter presence",
			query: Query{Ranges: []Range{{
				Start: Reference{Book: 1, Chapter: intPtr(1)},
				End:   &Reference{Book: 1},
			}}},
			wantErr: "chapter range invalid",
		},
		{
			name: "mismatched verse presence",
			query: Query{Ranges: []Range{{
				Start: Reference{Book: 1, Chapter: intPtr(1), Verse: intPtr(1)},
				End:   &Reference{Book: 1, Chapter: intPtr(2)},
			}}},
			wantErr: "verse range invalid",
		},
		{
			name: "same book start chapter after end chapter",
			query: Query{Ranges: []Range{{
				Start: Reference{Book: 1, Chapter: intPtr(4)},
				End:   &Reference{Book: 1, Chapter: intPtr(2)},
			}}},
			wantErr: "chapter range invalid",
		},
		{
			name: "same chapter start verse after end verse",
			query: Query{Ranges: []Range{{
				Start: Reference{Book: 1, Chapter: intPtr(1), Verse: intPtr(10)},
				End:   &Reference{Book: 1, Chapter: intPtr(1), Verse: intPtr(5)},
			}}},
			wantErr: "verse range invalid",
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			db, fdb := testutil.NewDB(t)
			svc := NewService(NewRepository(db))

			_, err := svc.GetScripture(tc.query)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got err=%v, want containing %q", err, tc.wantErr)
			}
			if len(fdb.Queries) != 0 {
				t.Fatalf("validation failure should not query DB, got %d queries", len(fdb.Queries))
			}
		})
	}

	t.Run("nil End defaults to Start and queries repository", func(t *testing.T) {
		db, fdb := testutil.NewDB(t, testutil.Step{
			Cols: []string{"book", "chapter", "verse", "text"},
			Rows: [][]driver.Value{{"Genesis", int64(1), int64(1), "In the beginning"}},
		})
		svc := NewService(NewRepository(db))

		verses, err := svc.GetScripture(Query{
			Translation: "KJV",
			Ranges:      []Range{{Start: Reference{Book: 1, Chapter: intPtr(1), Verse: intPtr(1)}}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(verses) != 1 || verses[0].Book != "Genesis" || verses[0].Text != "In the beginning" {
			t.Fatalf("unexpected verses: %+v", verses)
		}
		if len(fdb.Queries) != 1 || len(fdb.Queries[0].Args) != 7 {
			t.Fatalf("expected 1 query with 7 args, got %+v", fdb.Queries)
		}
	})
}

func TestHandlerEndpoints(t *testing.T) {
	db, _ := testutil.NewDB(t,
		testutil.Step{
			Cols: []string{"id", "book", "chapters"},
			Rows: [][]driver.Value{{int64(1), "Genesis", int64(50)}, {int64(43), "John", int64(21)}},
		},
		testutil.Step{
			Cols: []string{"count"},
			Rows: [][]driver.Value{{int64(21)}},
		},
		testutil.Step{
			Cols: []string{"book", "chapter", "verse", "text"},
			Rows: [][]driver.Value{{"John", int64(3), int64(16), "For God so loved the world"}},
		},
	)

	h := NewHandler(NewService(NewRepository(db)))
	r := chi.NewRouter()
	h.RegisterRoutes(r)

	t.Run("GET /books", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/books", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var books []BookInfo
		if err := json.NewDecoder(rec.Body).Decode(&books); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if len(books) != 2 || books[1].Book != "John" || books[1].Chapters != 21 {
			t.Fatalf("unexpected books: %+v", books)
		}
	})

	t.Run("GET /books/{book}/chapters", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/books/John/chapters", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var count int
		if err := json.NewDecoder(rec.Body).Decode(&count); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if count != 21 {
			t.Fatalf("got %d, want 21", count)
		}
	})

	t.Run("POST /scripture valid and invalid", func(t *testing.T) {
		badReq := httptest.NewRequest(http.MethodPost, "/scripture", strings.NewReader("{bad"))
		badRec := httptest.NewRecorder()
		r.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", badRec.Code)
		}

		emptyReq := httptest.NewRequest(http.MethodPost, "/scripture", strings.NewReader(`{"translation":"KJV","ranges":[]}`))
		emptyRec := httptest.NewRecorder()
		r.ServeHTTP(emptyRec, emptyReq)
		if emptyRec.Code != http.StatusBadRequest {
			t.Fatalf("empty ranges status = %d, want 400", emptyRec.Code)
		}

		payload, _ := json.Marshal(Query{
			Translation: "KJV",
			Ranges:      []Range{{Start: Reference{Book: 43, Chapter: intPtr(3), Verse: intPtr(16)}}},
		})
		okReq := httptest.NewRequest(http.MethodPost, "/scripture", bytes.NewReader(payload))
		okRec := httptest.NewRecorder()
		r.ServeHTTP(okRec, okReq)
		if okRec.Code != http.StatusOK {
			t.Fatalf("valid request status = %d, want 200 (%s)", okRec.Code, okRec.Body.String())
		}
		var verses []VerseInfo
		if err := json.NewDecoder(okRec.Body).Decode(&verses); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if len(verses) != 1 || verses[0].Verse != 16 {
			t.Fatalf("unexpected verses: %+v", verses)
		}
	})
}
