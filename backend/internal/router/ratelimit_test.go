package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/samuelt37/BibleMemory/internal/auth"
)

func rlConfig() RateLimitConfig {
	return RateLimitConfig{
		AnonRate: rate.Every(time.Hour), AnonBurst: 2, // slow refill: no sleeping in tests
		UserRate: rate.Every(time.Hour), UserBurst: 4,
		TrustedProxyHops: 1,
	}
}

func rlHandler(cfg RateLimitConfig) http.Handler {
	return RateLimit(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

// rlSend sends one request. remote is the connecting address, xff the
// X-Forwarded-For header (may be empty), userID 0 means anonymous.
func rlSend(h http.Handler, remote, xff string, userID int) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/check", nil)
	req.RemoteAddr = remote
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	if userID != 0 {
		req = req.WithContext(auth.WithUserID(req.Context(), userID))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func rlCodes(h http.Handler, n int, remote, xff string, userID int) string {
	var codes []int
	for i := 0; i < n; i++ {
		codes = append(codes, rlSend(h, remote, xff, userID).Code)
	}
	return fmt.Sprint(codes)
}

func TestRateLimit_AnonymousIsLimitedPerIP(t *testing.T) {
	h := rlHandler(rlConfig())

	if got := rlCodes(h, 3, "10.0.0.1:1111", "", 0); got != "[200 200 429]" {
		t.Errorf("same IP: got %s, want [200 200 429]", got)
	}
	if rec := rlSend(h, "10.0.0.1:2222", "", 0); rec.Code != http.StatusTooManyRequests {
		t.Errorf("same IP, different port: status=%d, want 429 (the port is not part of the key)", rec.Code)
	}
	if rec := rlSend(h, "10.0.0.2:1111", "", 0); rec.Code != http.StatusOK {
		t.Errorf("different IP: status=%d, want 200 (separate bucket)", rec.Code)
	}
}

func TestRateLimit_SignedInUsersAreKeyedByID(t *testing.T) {
	h := rlHandler(rlConfig())
	remote := "10.0.0.1:1111"

	if got := rlCodes(h, 3, remote, "", 0); got != "[200 200 429]" {
		t.Fatalf("anonymous: got %s, want [200 200 429]", got)
	}
	if got := rlCodes(h, 5, remote, "", 7); got != "[200 200 200 200 429]" {
		t.Errorf("user 7 on the same IP: got %s, want [200 200 200 200 429] (own bucket, own burst)", got)
	}
	if rec := rlSend(h, remote, "", 8); rec.Code != http.StatusOK {
		t.Errorf("user 8: status=%d, want 200 (separate bucket)", rec.Code)
	}
}

func TestRateLimit_ThrottledResponseSaysWhenToRetry(t *testing.T) {
	h := rlHandler(rlConfig())
	rlCodes(h, 2, "10.0.0.1:1111", "", 0)

	rec := rlSend(h, "10.0.0.1:1111", "", 0)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d, want 429", rec.Code)
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs <= 0 {
		t.Errorf("Retry-After=%q, want a positive number of seconds", rec.Header().Get("Retry-After"))
	}
}

func TestRateLimit_UsesTheTrustedProxyHop(t *testing.T) {
	h := rlHandler(rlConfig()) // 1 hop: the client is the last X-Forwarded-For entry
	proxy := "10.0.0.9:80"

	if got := rlCodes(h, 2, proxy, "9.9.9.9, 1.1.1.1", 0); got != "[200 200]" {
		t.Fatalf("got %s, want [200 200]", got)
	}
	if rec := rlSend(h, proxy, "5.5.5.5, 1.1.1.1", 0); rec.Code != http.StatusTooManyRequests {
		t.Errorf("spoofed leading entry: status=%d, want 429 (same real client)", rec.Code)
	}
	if rec := rlSend(h, proxy, "5.5.5.5, 2.2.2.2", 0); rec.Code != http.StatusOK {
		t.Errorf("different real client: status=%d, want 200", rec.Code)
	}
	if rec := rlSend(h, proxy, "3.3.3.3", 0); rec.Code != http.StatusOK {
		t.Errorf("single-entry header: status=%d, want 200", rec.Code)
	}
}

func TestRateLimit_ZeroHopsIgnoresForwardedHeader(t *testing.T) {
	cfg := rlConfig()
	cfg.TrustedProxyHops = 0
	h := rlHandler(cfg)

	rlSend(h, "10.0.0.1:1111", "1.1.1.1", 0)
	rlSend(h, "10.0.0.1:1111", "2.2.2.2", 0)
	if rec := rlSend(h, "10.0.0.1:1111", "3.3.3.3", 0); rec.Code != http.StatusTooManyRequests {
		t.Errorf("status=%d, want 429: with 0 hops the header must be ignored, so a client can't dodge the limit by changing it", rec.Code)
	}
}

func TestRateLimit_RenderProxyChain(t *testing.T) {
	cfg := rlConfig()
	cfg.TrustedProxyHops = 3 // client, Cloudflare edge, Render's internal proxy
	h := rlHandler(cfg)

	// the same visitor, with proxy addresses that change on every request
	chains := []string{
		"203.0.113.7, 172.71.151.125, 10.26.3.41",
		"203.0.113.7, 172.71.150.33, 10.26.3.41",
		"203.0.113.7, 104.23.160.112, 10.29.105.194",
	}
	var codes []int
	for _, xff := range chains {
		codes = append(codes, rlSend(h, "[::1]:38222", xff, 0).Code)
	}
	if fmt.Sprint(codes) != "[200 200 429]" {
		t.Errorf("same visitor behind changing proxies: got %v, want [200 200 429]", codes)
	}

	// a different visitor behind the same proxies has their own bucket
	if rec := rlSend(h, "[::1]:38222", "198.51.100.9, 172.71.151.125, 10.26.3.41", 0); rec.Code != http.StatusOK {
		t.Errorf("different visitor: status=%d, want 200", rec.Code)
	}
}
