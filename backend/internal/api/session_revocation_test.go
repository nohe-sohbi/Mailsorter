package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/auth"
	"github.com/nohe-sohbi/mailsorter/backend/internal/crypto"
	"github.com/nohe-sohbi/mailsorter/backend/internal/database"
	"github.com/nohe-sohbi/mailsorter/backend/internal/gmail"
	"github.com/nohe-sohbi/mailsorter/backend/internal/metrics"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// newRevocationTestHandler is a Handler whose Mongo points at a dead address
// with a short server-selection timeout, so the best-effort tombstone write in
// revokeSessions fails fast instead of blocking on the 30 s driver default.
func newRevocationTestHandler(t *testing.T) *Handler {
	t.Helper()
	cli, err := mongo.Connect(context.Background(),
		options.Client().ApplyURI("mongodb://127.0.0.1:1").SetServerSelectionTimeout(150*time.Millisecond))
	if err != nil {
		t.Fatalf("connect (no dial yet): %v", err)
	}
	t.Cleanup(func() { _ = cli.Disconnect(context.Background()) })
	return &Handler{
		db:           &database.Database{Client: cli, DB: cli.Database("mailsorter")},
		gmailService: gmail.NewService("", "", ""),
		encryptor:    crypto.NewEncryptor(testSecret),
		auth:         auth.NewManager(testSecret),
		metrics:      metrics.New(),
		startedAt:    time.Now(),
	}
}

// okHandler stands in for any protected route: it only records the identity the
// middleware vouched for.
func okHandler(seen *string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = r.Header.Get("X-User-Email")
		w.WriteHeader(http.StatusOK)
	})
}

func protectedReq(token string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/usage", nil)
	r.RemoteAddr = "172.18.0.5:41234"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

// The core of the issue: a token whose signature and expiry are both fine must
// be refused once the account revoked it, and a token minted after the
// revocation must keep working.
func TestRevokedSessionIsRefused(t *testing.T) {
	h := newTestHandler(t)
	email := "me@example.com"

	var seen string
	mw := h.authMiddleware(okHandler(&seen))

	token := h.auth.IssueSession(email)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, protectedReq(token))
	if w.Code != http.StatusOK || seen != email {
		t.Fatalf("fresh token: status=%d identity=%q, want 200 and %q", w.Code, seen, email)
	}

	// Revoke (in-memory half; the dead Mongo only makes the persist fail).
	h.sessions().revoke(email, time.Now())

	w = httptest.NewRecorder()
	mw.ServeHTTP(w, protectedReq(token))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token: status=%d, want 401", w.Code)
	}

	// A token issued after the revocation is a new lease and must pass. The
	// sleep outlasts one clock tick: on a host with a coarse clock (Windows
	// ~15.6 ms), two time.Now() calls in the same tick read equal and a fresh
	// token would carry the revocation's own instant.
	time.Sleep(50 * time.Millisecond)
	fresh := h.auth.IssueSession(email)
	w = httptest.NewRecorder()
	mw.ServeHTTP(w, protectedReq(fresh))
	if w.Code != http.StatusOK {
		t.Fatalf("token issued after revocation: status=%d, want 200", w.Code)
	}
}

// POST /api/auth/logout over the real router must kill the token: the same
// bearer that opened the session gets 401 right after.
func TestLogoutRevokesTheSession(t *testing.T) {
	h := newRevocationTestHandler(t)
	srv := httptest.NewServer(h.SetupRoutes())
	t.Cleanup(srv.Close)

	email := "me@example.com"
	token := h.auth.IssueSession(email)

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("logout status = %d, want 200", res.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/usage", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/usage after logout = %d, want 401: the token survived the logout", res.StatusCode)
	}

	// Logout without a token is a 401, not a silent 200.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/auth/logout", nil)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("logout without token = %d, want 401", res.StatusCode)
	}
}

// The issue's test: issue a token, delete the account, the token must be
// refused. Erasure is what DeleteAccount does, and it now revokes first, so the
// answer to the deletion does not change the fact that the session is dead.
func TestDeleteAccountRevokesTheSession(t *testing.T) {
	h := newRevocationTestHandler(t)
	email := "me@example.com"

	token := h.auth.IssueSession(email)
	_, issuedAt, err := h.auth.VerifySessionClaims(token)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/account", nil)
	req.Header.Set("X-User-Email", email)
	w := httptest.NewRecorder()
	h.DeleteAccount(w, req)

	if !h.sessions().revokedEmail(email, issuedAt) {
		t.Fatalf("DeleteAccount did not revoke the session of %s", email)
	}

	var seen string
	mw := h.authMiddleware(okHandler(&seen))
	w = httptest.NewRecorder()
	mw.ServeHTTP(w, protectedReq(token))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("token of a deleted account: status=%d, want 401", w.Code)
	}
}
