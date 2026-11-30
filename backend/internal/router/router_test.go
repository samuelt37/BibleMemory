package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/auth"
	"github.com/samuelt37/BibleMemory/internal/notes"
	"github.com/samuelt37/BibleMemory/internal/scripture"
	"github.com/samuelt37/BibleMemory/internal/session"
	"github.com/samuelt37/BibleMemory/internal/summary"
)

func TestExtractBearerToken(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"", ""},
		{"Basic abc", ""},
		{"Bearer ", ""},
		{"Bearer tok123", "tok123"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		if got := extractBearerToken(req); got != tc.want {
			t.Errorf("extractBearerToken(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestAuthMiddlewares(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := auth.UserIDFromContext(r.Context())
		if ok {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	t.Run("RequireAuth rejects missing or invalid bearer tokens", func(t *testing.T) {
		mw := RequireAuth(nil)(okHandler)

		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("missing token status = %d, want 401", rec.Code)
		}

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer not-a-valid-jwt")
		rec = httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("invalid token status = %d, want 401", rec.Code)
		}
	})

	t.Run("OptionalAuth fails open as anonymous", func(t *testing.T) {
		mw := OptionalAuth(nil)(okHandler)

		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/check", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("no token status = %d, want 200", rec.Code)
		}

		req := httptest.NewRequest(http.MethodPost, "/check", nil)
		req.Header.Set("Authorization", "Bearer malformed.jwt.token")
		rec = httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("invalid token status = %d, want 200", rec.Code)
		}
	})
}

func TestNewRouter(t *testing.T) {
	r := NewRouter(
		scripture.NewHandler(scripture.NewService(nil)),
		summary.NewHandler(summary.NewService(nil, nil)),
		session.NewHandler(session.NewService(nil)),
		notes.NewHandler(notes.NewService(nil, nil, nil, nil)),
		nil,
	)

	t.Run("GET / and GET /health", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / status = %d, want 200", rec.Code)
		}
		var body map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || body["status"] != "ok" {
			t.Fatalf("unexpected / body: %v err=%v", body, err)
		}

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /health status = %d, want 200", rec.Code)
		}
	})

	t.Run("protected routes require auth", func(t *testing.T) {
		for _, path := range []string{"/sessions/history", "/notes"} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("GET %s without token status = %d, want 401", path, rec.Code)
			}
		}
	})

	t.Run("CORS preflight headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/health", nil)
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Access-Control-Request-Method", "GET")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Header().Get("Access-Control-Allow-Origin") == "" {
			t.Fatal("expected Access-Control-Allow-Origin header on CORS preflight")
		}
	})
}
