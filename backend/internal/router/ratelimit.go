package router

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/samuelt37/BibleMemory/internal/auth"
)

// RateLimitConfig sets request limits for a route. Anonymous callers are keyed
// by client IP, signed-in users by user id (so RateLimit must run after OptionalAuth).
type RateLimitConfig struct {
	AnonRate  rate.Limit // sustained requests per second for anonymous callers
	AnonBurst int
	UserRate  rate.Limit // sustained requests per second for signed-in users
	UserBurst int
	Now       func() time.Time

	// TrustedProxyHops is how many proxies in front of the server append to
	// X-Forwarded-For. The client IP is the Nth entry from the right. 0 ignores
	// the header and uses the connection's address.
	TrustedProxyHops int
}

// sweepInterval is how often idle clients are forgotten.
const sweepInterval = time.Minute

type limiterEntry struct {
	lim   *rate.Limiter
	burst int
}

type rateLimiter struct {
	cfg       RateLimitConfig
	mu        sync.Mutex
	entries   map[string]*limiterEntry
	lastSweep time.Time
}

func newRateLimiter(cfg RateLimitConfig) *rateLimiter {
	return &rateLimiter{cfg: cfg, entries: map[string]*limiterEntry{}}
}

func (rl *rateLimiter) now() time.Time {
	if rl.cfg.Now != nil {
		return rl.cfg.Now()
	}
	return time.Now()
}

func (rl *rateLimiter) limiterFor(key string, r rate.Limit, burst int) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	e, ok := rl.entries[key]
	if !ok {
		e = &limiterEntry{lim: rate.NewLimiter(r, burst), burst: burst}
		rl.entries[key] = e
	}
	return e.lim
}

// size is the number of clients currently tracked.
func (rl *rateLimiter) size() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.entries)
}

func (rl *rateLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := rl.now()
		rl.sweep(now)

		var lim *rate.Limiter
		if userID, ok := auth.UserIDFromContext(r.Context()); ok && userID != 0 {
			lim = rl.limiterFor("user:"+strconv.Itoa(userID), rl.cfg.UserRate, rl.cfg.UserBurst)
		} else {
			lim = rl.limiterFor("ip:"+clientIP(r, rl.cfg.TrustedProxyHops), rl.cfg.AnonRate, rl.cfg.AnonBurst)
		}

		// every limiter call takes the same `now`, so a test clock stays consistent
		res := lim.ReserveN(now, 1)
		delay := res.DelayFrom(now)
		if !res.OK() || delay > 0 {
			secs := 60 // limiter can never serve this request
			if res.OK() {
				secs = int(math.Ceil(delay.Seconds()))
			}
			res.CancelAt(now) // a refused request must not use up future capacity
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RateLimit returns middleware that answers 429 with a Retry-After header once a caller exceeds the limit.
func RateLimit(cfg RateLimitConfig) func(http.Handler) http.Handler {
	return newRateLimiter(cfg).middleware
}

// clientIP returns the caller's address. With hops == 0 it is the connection's
// address. Otherwise it is the hops-th entry from the right of X-Forwarded-For,
// the entry appended by the outermost proxy we trust. Entries further left are
// supplied by the client and are never trusted. A missing or too-short header
// falls back to the connection's address.
func clientIP(r *http.Request, hops int) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	if hops <= 0 {
		return remote
	}
	header := r.Header.Get("X-Forwarded-For")
	if header == "" {
		return remote
	}
	parts := strings.Split(header, ",")
	if len(parts) < hops {
		return remote
	}
	if ip := strings.TrimSpace(parts[len(parts)-hops]); ip != "" {
		return ip
	}
	return remote
}

// sweep forgets clients whose bucket has fully refilled. A fresh limiter would
// behave identically, so forgetting them hands out no extra capacity. It runs at
// most once per sweepInterval, on the request path, so there is no goroutine to leak.
func (rl *rateLimiter) sweep(now time.Time) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if !rl.lastSweep.IsZero() && now.Sub(rl.lastSweep) < sweepInterval {
		return
	}
	rl.lastSweep = now
	for key, e := range rl.entries {
		if e.lim.TokensAt(now) >= float64(e.burst) {
			delete(rl.entries, key)
		}
	}
}
