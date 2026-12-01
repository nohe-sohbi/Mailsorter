package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// sessionRevoker is the in-memory half of session revocation: for each account,
// the instant from which previously issued session tokens stop verifying. A
// stolen or leaked token can no longer be replayed for its full 30-day life
// once the owner logs out or deletes the account.
//
// The map is seeded from the session_revocations collection at boot and every
// revocation is also persisted there (best effort), so a restart does not
// resurrect revoked tokens. The in-memory copy is what the request path reads:
// revocation must not add a datastore round-trip to every authenticated
// request.
type sessionRevoker struct {
	mu sync.Mutex
	m  map[string]time.Time
}

func newSessionRevoker() *sessionRevoker {
	return &sessionRevoker{m: make(map[string]time.Time)}
}

// sessionRevocationID keys the tombstone by a hash of the email rather than the
// email itself: erasing an account must not leave the address behind in a
// collection of its own.
func sessionRevocationID(email string) string {
	sum := sha256.Sum256([]byte(email))
	return hex.EncodeToString(sum[:])
}

// revoke marks every token issued before at as invalid for email.
func (s *sessionRevoker) revoke(email string, at time.Time) {
	key := sessionRevocationID(email)
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.m[key]; ok && cur.After(at) {
		return // keep the latest revocation only
	}
	s.m[key] = at
}

// validAfter reports the revocation instant for email, if it was ever revoked.
func (s *sessionRevoker) validAfter(email string) (time.Time, bool) {
	key := sessionRevocationID(email)
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.m[key]
	return at, ok
}

// load seeds the map from the persisted tombstones at boot. Best effort: a
// datastore that is down at boot logs and the revoker starts empty, same as a
// fresh instance.
func (s *sessionRevoker) load(ctx context.Context, coll *mongo.Collection) {
	if coll == nil {
		return
	}
	cursor, err := coll.Find(ctx, bson.M{})
	if err != nil {
		log.Printf("session revocation: could not load tombstones: %v", err)
		return
	}
	defer cursor.Close(ctx)
	var rows []struct {
		ID         string    `bson:"_id"`
		ValidAfter time.Time `bson:"validAfter"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		log.Printf("session revocation: could not read tombstones: %v", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range rows {
		if row.ValidAfter.After(s.m[row.ID]) {
			s.m[row.ID] = row.ValidAfter
		}
	}
}

// revokedEmail reports whether a token issued at issuedAt for email is still
// valid: a revocation at or before the issue time leaves it valid, one after
// it does not. Tokens in the legacy format carry no issue time and are treated
// as issued at the zero time, so any revocation kills them.
func (s *sessionRevoker) revokedEmail(email string, issuedAt time.Time) bool {
	at, ok := s.validAfter(email)
	if !ok {
		return false
	}
	return !issuedAt.After(at)
}

// sessions is the lazy revoker accessor: tests build Handler literals field by
// field, and a nil revoker would silently disable revocation instead of failing
// loudly, the same way a nil limiter would.
func (h *Handler) sessions() *sessionRevoker {
	h.revokerOnce.Do(func() {
		h.revoker = newSessionRevoker()
	})
	return h.revoker
}

// revokeSessions kills every session token issued so far for email: in memory
// immediately, and persisted best effort so a restart keeps them dead. The
// persistence gets its own short deadline: revocation must not wait on a
// hanging datastore, the in-memory half is what protects the running instance.
func (h *Handler) revokeSessions(ctx context.Context, email string) {
	now := time.Now()
	h.sessions().revoke(email, now)
	if h.db == nil {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_, err := h.db.SessionRevocations().UpdateOne(pctx,
		bson.M{"_id": sessionRevocationID(email)},
		bson.M{
			"$set":         bson.M{"validAfter": now, "updatedAt": now},
			"$setOnInsert": bson.M{"createdAt": now},
		},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		log.Printf("session revocation: could not persist the tombstone of %s: %v", email, err)
	}
}

// Logout revokes the caller's session server-side, so the token stops
// verifying immediately instead of living out its 30 days. The route sits
// under the public /api/auth/ prefix, so the handler enforces the session
// itself.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	email, _, err := h.auth.VerifySessionClaims(token)
	if token == "" || err != nil {
		writeError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	h.revokeSessions(r.Context(), email)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged out"})
}
