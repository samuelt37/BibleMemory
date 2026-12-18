package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/samuelt37/BibleMemory/internal/auth"
	"github.com/samuelt37/BibleMemory/internal/notes"
	"github.com/samuelt37/BibleMemory/internal/publicsource"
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
		publicsource.NewHandler(publicsource.NewService(nil)),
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
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/sessions/history"},
			{http.MethodGet, "/notes/counts-by-book"},
			{http.MethodPost, "/public/sources"},
			{http.MethodPost, "/public/sources/1/publish"},
			{http.MethodPost, "/public/sources/1/unpublish"},
			{http.MethodGet, "/notes/1/sources"},
			{http.MethodPut, "/notes/1/sources"},
			{http.MethodGet, "/me/permissions"},
			{http.MethodDelete, "/public/sources/1"},
		} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s without token status = %d, want 401", tc.method, tc.path, rec.Code)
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

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

var rlOK = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

func TestRateLimit_IdleClientsAreForgotten(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)}
	cfg := rlConfig() // burst 2, one token per hour: a drained bucket needs 2h to refill
	cfg.Now = clock.Now
	rl := newRateLimiter(cfg)
	h := rl.middleware(rlOK)

	for _, remote := range []string{"10.0.0.1:1", "10.0.0.2:1", "10.0.0.3:1"} {
		rlSend(h, remote, "", 0)
	}
	if got := rl.size(); got != 3 {
		t.Fatalf("tracked clients = %d, want 3", got)
	}

	clock.Advance(3 * time.Hour) // every bucket is full again
	rlSend(h, "10.0.0.4:1", "", 0)
	if got := rl.size(); got != 1 {
		t.Errorf("tracked clients after the sweep = %d, want 1 (only the active one)", got)
	}

	// forgetting is invisible: a returning client still gets exactly a full burst
	if got := rlCodes(h, 3, "10.0.0.1:1", "", 0); got != "[200 200 429]" {
		t.Errorf("returning client: got %s, want [200 200 429]", got)
	}
}

func TestRateLimit_ClientsStillBeingLimitedAreKept(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)}
	cfg := rlConfig()
	cfg.Now = clock.Now
	rl := newRateLimiter(cfg)
	h := rl.middleware(rlOK)

	if got := rlCodes(h, 3, "10.0.0.1:1", "", 0); got != "[200 200 429]" {
		t.Fatalf("drain: got %s, want [200 200 429]", got)
	}
	clock.Advance(30 * time.Minute) // half a token back: still limited
	rlSend(h, "10.0.0.2:1", "", 0)  // another client triggers a sweep

	if got := rl.size(); got != 2 {
		t.Errorf("tracked clients = %d, want 2 (the limited client must be kept)", got)
	}
	if rec := rlSend(h, "10.0.0.1:1", "", 0); rec.Code != http.StatusTooManyRequests {
		t.Errorf("limited client: status=%d, want 429 (eviction must never hand out free capacity)", rec.Code)
	}
}

func TestOptionalAuth_BadOrMissingTokenProceedsAnonymously(t *testing.T) {
	for _, tc := range []struct{ name, header string }{
		{"no header", ""},
		{"garbage token", "Bearer not-a-real-token"},
		{"empty bearer", "Bearer "},
		{"wrong scheme", "Basic abc123"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sawUser := false
			h := OptionalAuth(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, sawUser = auth.UserIDFromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(http.MethodGet, "/public/sources", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("status=%d, want 200 (a bad token must not block public routes)", rec.Code)
			}
			if sawUser {
				t.Errorf("a user id was set for an unverifiable token")
			}
		})
	}
}
