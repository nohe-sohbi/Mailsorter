package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/auth"
)

// ctxKey is a private type for request-scoped context values.
type ctxKey string

const requestIDKey ctxKey = "requestID"

// publicPrefixes are the routes reachable without a session token: health,
// the OAuth handshake, the boot-time configuration probe, the Pro waitlist
// (whose whole point is to capture cold traffic that has no account yet), and
// the Stripe webhook (which authenticates itself via its HMAC signature).
//
// Only /api/config/status is public, never the whole /api/config/ prefix: the
// Gmail credentials are a single instance-wide config, so an unauthenticated
// write there would hijack the OAuth flow for every user. They now live in
// environment variables and have no HTTP surface at all.
var publicPrefixes = []string{
	"/health",
	"/metrics",
	"/api/auth/",
	"/api/config/status",
	"/api/providers",
	"/api/waitlist",
	"/api/billing/webhook",
}

func isPublicPath(path string) bool {
	for _, p := range publicPrefixes {
		if path == p || strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// authMiddleware enforces a valid session token on every non-public route.
//
// Crucially, it ALWAYS strips any client-supplied X-User-Email header first and
// only re-sets it after verifying the bearer token. Downstream handlers keep
// reading X-User-Email, but its value is now server-vouched rather than blindly
// trusted from the request, closing the impersonation hole.
//
// On public routes it still identifies the caller when it can: a valid token
// gets X-User-Email set, an absent or bad one is simply not an error. That lets
// a public handler like the waitlist tell an existing user from an anonymous
// visitor without ever requiring a session.
func (h *Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never let a caller smuggle in an identity.
		r.Header.Del("X-User-Email")

		public := isPublicPath(r.URL.Path)

		token := bearerToken(r)
		if token == "" {
			if public {
				next.ServeHTTP(w, r)
				return
			}
			writeError(w, http.StatusUnauthorized, "Authentication required")
			return
		}

		email, issuedAt, err := h.auth.VerifySessionClaims(token)
		if err == nil && h.sessions().revokedEmail(email, issuedAt) {
			// The signature and the expiry are fine, but the account was
			// revoked after this token was issued (logout, deletion): the
			// token is dead, exactly like an expired one.
			err = auth.ErrRevoked
		}
		if err != nil {
			if public {
				// An expired or revoked token must not lock someone out of a
				// public route.
				next.ServeHTTP(w, r)
				return
			}
			writeError(w, http.StatusUnauthorized, "Invalid or expired session")
			return
		}

		r.Header.Set("X-User-Email", email)
		next.ServeHTTP(w, r)
	})
}

// bearerToken extracts a token from the Authorization header, tolerating both
// "Bearer <t>" and a bare token for convenience.
func bearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		return ""
	}
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return h
}

// recoverMiddleware turns a panic in any handler into a 500 instead of crashing
// the whole server process, logging the offending request for diagnosis.
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[panic] %s %s: %v", r.Method, r.URL.Path, rec)
				writeError(w, http.StatusInternalServerError, "Une erreur inattendue est survenue, réessayez dans un instant.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// requestIDMiddleware attaches a short request id to the context and response,
// so a log line can be correlated with a specific client request.
func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = newRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func newRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "req-" + time.Now().Format("150405.000000")
	}
	return hex.EncodeToString(b)
}

// statusRecorder captures the response status code for logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// loggingMiddleware emits one structured line per request once it completes.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		id, _ := r.Context().Value(requestIDKey).(string)
		log.Printf("[req %s] %s %s -> %d (%s)", id, r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

// --- Rate limiting -------------------------------------------------------

// defaultMaxBuckets is the hard ceiling on the bucket map: between two sweeps,
// a host rotating its apparent identity (a fresh unverified bearer per request,
// or one forged X-Real-IP per request from a misconfigured proxy) must not be
// able to grow the map without bound. 100k buckets is a few MB at most.
const defaultMaxBuckets = 100000

// rateLimiter is a small in-memory token-bucket limiter keyed per client. It
// caps abuse (and runaway clients) without any external dependency. Buckets are
// lazily created and periodically swept so memory stays bounded.
type rateLimiter struct {
	mu         sync.Mutex
	buckets    map[string]*bucket
	rate       float64 // tokens added per second
	capacity   float64 // max burst
	maxBuckets int
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newRateLimiter(ratePerSec, burst float64) *rateLimiter {
	rl := &rateLimiter{
		buckets:    make(map[string]*bucket),
		rate:       ratePerSec,
		capacity:   burst,
		maxBuckets: defaultMaxBuckets,
	}
	go rl.sweep()
	return rl
}

// allow reports whether a request from key may proceed, consuming one token.
func (rl *rateLimiter) allow(key string) bool {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.buckets[key]
	if !ok {
		// Hard ceiling on the map: when it is full, drop the stalest bucket
		// rather than let a rotating caller grow it forever.
		if len(rl.buckets) >= rl.maxBuckets {
			rl.evictStalest()
		}
		rl.buckets[key] = &bucket{tokens: rl.capacity - 1, last: now}
		return true
	}

	// Refill based on elapsed time, capped at capacity.
	b.tokens += now.Sub(b.last).Seconds() * rl.rate
	if b.tokens > rl.capacity {
		b.tokens = rl.capacity
	}
	b.last = now

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// evictStalest removes the bucket that has been idle the longest. Only called
// when the map is at its hard ceiling, so the O(n) walk stays rare.
func (rl *rateLimiter) evictStalest() {
	stalest := ""
	var oldest time.Time
	first := true
	for k, b := range rl.buckets {
		if first || b.last.Before(oldest) {
			stalest, oldest, first = k, b.last, false
		}
	}
	if !first {
		delete(rl.buckets, stalest)
	}
}

// sweep drops idle buckets so the map does not grow without bound.
func (rl *rateLimiter) sweep() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		rl.mu.Lock()
		for k, b := range rl.buckets {
			if now.Sub(b.last) > 10*time.Minute {
				delete(rl.buckets, k)
			}
		}
		rl.mu.Unlock()
	}
}

// middlewareBy throttles requests per client, as named by key. The webhook is
// exempt: Stripe controls its own rate.
func (rl *rateLimiter) middlewareBy(key func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/billing/webhook") || r.URL.Path == "/health" || r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}
			if !rl.allow(key(r)) {
				w.Header().Set("Retry-After", "1")
				writeError(w, http.StatusTooManyRequests, "Too many requests")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// maxBearerLen bounds the token string we are willing to run the HMAC over as
// a rate-limit key. A session token is ~100 chars; anything past this is not a
// token, and hashing a megabyte of attacker-controlled header per request is
// CPU we would rather not spend. Such a string simply fails verification.
const maxBearerLen = 4096

// rateKey names the caller for the global limiter: the account behind a VALID
// session, otherwise the visitor's address.
//
// The bearer string itself used to be the key, read before anyone checked it,
// so a made-up token was a fresh bucket: a client sending a new one with each
// request was never limited at all, and kept a map entry alive per request.
// Keying on the verified account also gives one person's several sessions one
// bucket, which is what "per client" meant. An unverified (or absurdly long)
// bearer is never used as a key: the caller falls back to its network address,
// so N made-up tokens from one address share one bucket and hit 429.
func (h *Handler) rateKey(r *http.Request) string {
	if t := bearerToken(r); t != "" && len(t) <= maxBearerLen && h.auth != nil {
		if email, err := h.auth.VerifySession(t); err == nil {
			return "user:" + email
		}
	}
	return "ip:" + clientIP(r)
}

// clientIP is the visitor's address, which in production is not the TCP peer.
//
// Every request reaches the backend through the frontend's nginx, so the peer
// is always nginx, and keying on it put every visitor in one bucket: one
// script failing logins locked everybody out of signing in. nginx sets
// X-Real-IP to the visitor's address, overwriting whatever the visitor sent.
// The header is believed only from a loopback or private peer, which is where
// that proxy sits: a request reaching the backend from the internet directly
// cannot pick its own address by sending the header.
func clientIP(r *http.Request) string {
	peer := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		peer = host
	}
	if ip := net.ParseIP(peer); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if real := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); real != nil {
			return real.String()
		}
	}
	return peer
}

// securityHeadersMiddleware enforces standard security headers on all responses
// to protect against clickjacking, MIME-type sniffing, cross-site scripting, and referrer leaks.
func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		w.Header().Set("X-Permitted-Cross-Domain-Policies", "none")

		next.ServeHTTP(w, r)
	})
}
