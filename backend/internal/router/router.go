package router

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/samuelt37/BibleMemory/internal/notes"
	"github.com/samuelt37/BibleMemory/internal/publicsource"
	"github.com/samuelt37/BibleMemory/internal/scripture"
	"github.com/samuelt37/BibleMemory/internal/session"
	"github.com/samuelt37/BibleMemory/internal/summary"
	"github.com/samuelt37/BibleMemory/internal/user"
	"golang.org/x/time/rate"
)

func NewRouter(
	scriptureHandler *scripture.Handler,
	summaryHandler *summary.Handler,
	sessionHandler *session.Handler,
	noteHandler *notes.Handler,
	publicSourceHandler *publicsource.Handler,
	userService *user.Service,
) *chi.Mux {
	r := chi.NewRouter()

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link", "Retry-After"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message":"Bible Memory API is running","status":"ok"}`))
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"status":"ok"}`)
	})

	// public sources: anonymous allowed; signed-in owners also see their own drafts
	r.Group(func(g chi.Router) {
		g.Use(OptionalAuth(userService))
		publicSourceHandler.RegisterRoutes(g)
		noteHandler.RegisterPublicRoutes(g)
		scriptureHandler.RegisterRoutes(g)
	})

	// temporary: shows what the proxy sends, so TrustedProxyHops can be set from real data
	logClient := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Printf("check: remote=%s xff=%q", r.RemoteAddr, r.Header.Get("X-Forwarded-For"))
			next.ServeHTTP(w, r)
		})
	}

	// limits per client: signed-in users by id, anonymous callers by IP
	checkLimit := RateLimit(RateLimitConfig{
		AnonRate:         rate.Every(6 * time.Second), // refills 10 a minute
		AnonBurst:        5,                           // a fresh visitor can send 5 at once
		UserRate:         rate.Every(2 * time.Second), // refills 30 a minute
		UserBurst:        10,
		TrustedProxyHops: 1, // confirm from the log line below
	})

	// /check works for both logged-out and logged-in users;
	r.With(OptionalAuth(userService), logClient, checkLimit).Post("/check", summaryHandler.CheckSummary)

	// protected routes — require login
	r.Group(func(protected chi.Router) {
		protected.Use(RequireAuth(userService))
		sessionHandler.RegisterRoutes(protected)
		noteHandler.RegisterRoutes(protected)
	})

	return r
}
