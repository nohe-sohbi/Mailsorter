package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"hash/fnv"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/mailer"
	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
	"github.com/nohe-sohbi/mailsorter/backend/internal/smtpsend"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

// A forgotten password, by mail. Two routes and one rule that shapes both:
// nothing in an answer may say whether an address has an account. So the
// request answers the same bytes for every address, at the same speed (the
// lookup and the sending happen after the answer), and the link is the only
// thing that differs, in a mailbox only the owner reads.
//
// The link carries a random token. Only its SHA-256 is stored, in
// password_resets, so a copy of the database opens nothing; it works once
// (usedAt is set atomically before the password changes) and for 30 minutes
// (expiresAt, also a TTL index that clears the collection on its own), and
// asking again spends the previous one.
// Changing the password revokes every session issued before, through the
// same revocation as a sign-out.

// ResetMailConfig is where the instance sends a password reset link from: an
// SMTP server of the operator's (SMTP_* env vars), not a user's mailbox, since
// the person asking is by definition not signed in.
type ResetMailConfig struct {
	Endpoint provider.Endpoint
	Username string
	Password string
	From     string
}

// EnableResetMail turns the forgotten-password link on, sent through c. Left
// off (nil), the link is not offered and the routes answer 503.
func (h *Handler) EnableResetMail(c *ResetMailConfig) {
	h.resetMail = c
}

// resetLinkTTL is how long a link stays valid: long enough to switch to the
// mailbox and back, short enough that a link found later in an old mail is dead.
const resetLinkTTL = 30 * time.Minute

// The sending server is the operator's, and the request is anonymous: without a
// cap, anyone could register any address and make the instance mail it a
// thousand times an hour, burning the operator's quota and sender reputation
// until the feature stopped working for everyone. So an address gets at most
// resetMailsPerHour links an hour (counted on the stored rows, which live an
// hour: purgeAt, not the 30-minute expiresAt, carries the TTL; so a restart
// does not reset it), and at most resetSendsAtOnce links leave at a time.
// Past either, the request is answered as usual and nothing is sent.
//
// The requests for one address run one after the other (resetLockFor):
// counting, storing and spending the earlier links must not interleave, or
// a burst of simultaneous requests spends every link it made and fills the
// hourly cap, leaving the person with no live link and no way to ask for
// one. One process serves the API (the background loops assume it too), so
// an in-process lock is enough.
const (
	resetMailsPerHour = 3
	resetSendsAtOnce  = 4
)

var resetSendSlots = make(chan struct{}, resetSendsAtOnce)

// resetLocks serializes the requests for one address. Striped rather than one
// lock per address: a map keyed by every address asked for would grow with
// each one an attacker tries.
var resetLocks [64]sync.Mutex

func resetLockFor(email string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(email)) // hash.Hash32.Write never returns an error
	return &resetLocks[h.Sum32()%uint32(len(resetLocks))]
}

// resetRowLife is how long a request's row stays, used or not: the hour the
// cap counts over.
const resetRowLife = time.Hour

const (
	resetUnavailableMessage = "La réinitialisation du mot de passe n'est pas disponible sur cette instance."
	resetLinkDeadMessage    = "Ce lien n'est plus valable. Demandez-en un nouveau."
)

// ForgotPassword sends a reset link to the address, if it has a password
// account. The answer is identical either way.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	if h.resetMail == nil {
		writeError(w, http.StatusServiceUnavailable, resetUnavailableMessage)
		return
	}
	var req models.ForgotPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !isValidEmail(email) {
		writeError(w, http.StatusBadRequest, "Adresse email invalide.")
		return
	}

	limiter := h.signInLimiter()
	if !limiter.allow("ip:"+clientIP(r)) || !limiter.allow("forgot:"+email) {
		w.Header().Set("Retry-After", "3")
		writeError(w, http.StatusTooManyRequests, "Trop de tentatives. Patientez quelques instants.")
		return
	}

	// After the answer, on its own clock: an address with an account would
	// otherwise answer slower than one without, by the length of a lookup and
	// of an SMTP conversation.
	select {
	case resetSendSlots <- struct{}{}:
		go func() {
			defer func() { <-resetSendSlots }()
			h.sendResetLink(email)
		}()
	default:
		log.Printf("password reset: %d links already leaving, this request sends nothing", resetSendsAtOnce)
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
}

// sendResetLink does the work behind ForgotPassword. Every failure is logged
// and nothing else: the person asking was already answered, and telling them
// would tell anyone whether the address exists.
func (h *Handler) sendResetLink(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	lock := resetLockFor(email)
	lock.Lock()
	defer lock.Unlock()

	var user models.User
	err := h.db.Users().FindOne(ctx, bson.M{"email": email}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return
	}
	if err != nil {
		log.Printf("password reset: looking up an account failed: %v", err)
		return
	}
	// An account without a password signs in with Google or with its mailbox:
	// there is no password to reset, and a link would create one behind the
	// person's back.
	if user.PasswordHash == "" {
		return
	}

	now := time.Now()
	recent, err := h.db.PasswordResets().CountDocuments(ctx,
		bson.M{"userId": email, "createdAt": bson.M{"$gte": now.Add(-time.Hour)}})
	if err != nil {
		log.Printf("password reset: counting recent links failed: %v", err)
		return
	}
	if recent >= resetMailsPerHour {
		log.Printf("password reset: %d links in the last hour for one address, this request sends nothing", recent)
		return
	}

	token, err := randomToken(32)
	if err != nil {
		log.Printf("password reset: drawing a token failed: %v", err)
		return
	}
	res, err := h.db.PasswordResets().InsertOne(ctx, models.PasswordReset{
		UserID:    email,
		TokenHash: resetTokenHash(token),
		ExpiresAt: now.Add(resetLinkTTL),
		PurgeAt:   now.Add(resetRowLife),
		CreatedAt: now,
	})
	if err != nil {
		log.Printf("password reset: storing the link failed: %v", err)
		return
	}
	// One live link per account: every earlier unspent one is spent now. The
	// requests for this address are serialized (resetLockFor), so the link
	// just stored is the newest and stays alive. The rows stay, spent, so the
	// hourly count above still sees them.
	if _, err := h.db.PasswordResets().UpdateMany(ctx,
		bson.M{"userId": email, "usedAt": bson.M{"$exists": false}, "_id": bson.M{"$ne": res.InsertedID}},
		bson.M{"$set": bson.M{"usedAt": now}},
	); err != nil {
		log.Printf("password reset: spending earlier links failed: %v", err)
	}

	link := strings.TrimRight(h.billing.AppBaseURL, "/") + "/reinitialiser?jeton=" + url.QueryEscape(token)
	from := h.resetMail.From
	message := resetMail(from, email, link, now)
	creds := smtpsend.Credentials{
		Endpoint: h.resetMail.Endpoint,
		Username: h.resetMail.Username,
		Password: h.resetMail.Password,
	}
	if err := smtpsend.Send(ctx, creds, from, []string{email}, message); err != nil {
		log.Printf("password reset: sending the link failed: %v", err)
	}
}

// ResetPassword sets a new password from a link, once.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	if h.resetMail == nil {
		writeError(w, http.StatusServiceUnavailable, resetUnavailableMessage)
		return
	}
	var req models.ResetPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if msg := passwordProblem(req.Password); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !h.signInLimiter().allow("ip:" + clientIP(r)) {
		w.Header().Set("Retry-After", "3")
		writeError(w, http.StatusTooManyRequests, "Trop de tentatives. Patientez quelques instants.")
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		writeError(w, http.StatusBadRequest, resetLinkDeadMessage)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Spent before the password changes, in one atomic step: two requests
	// racing on the same link cannot both get past here.
	now := time.Now()
	var link models.PasswordReset
	err := h.db.PasswordResets().FindOneAndUpdate(ctx,
		bson.M{"tokenHash": resetTokenHash(token), "usedAt": bson.M{"$exists": false}, "expiresAt": bson.M{"$gt": now}},
		bson.M{"$set": bson.M{"usedAt": now}},
		options.FindOneAndUpdate().SetReturnDocument(options.Before),
	).Decode(&link)
	if errors.Is(err, mongo.ErrNoDocuments) {
		writeError(w, http.StatusBadRequest, resetLinkDeadMessage)
		return
	}
	if err != nil {
		log.Printf("password reset: reading a link failed: %v", err)
		writeError(w, http.StatusInternalServerError, "Le mot de passe n'a pas pu être changé. Réessayez dans un instant.")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("password reset: hashing failed: %v", err)
		writeError(w, http.StatusInternalServerError, "Le mot de passe n'a pas pu être changé. Réessayez dans un instant.")
		return
	}
	res, err := h.db.Users().UpdateOne(ctx,
		bson.M{"email": link.UserID},
		bson.M{"$set": bson.M{"passwordHash": string(hash), "updatedAt": now}},
	)
	if err != nil {
		log.Printf("password reset: saving the password of %s failed: %v", link.UserID, err)
		writeError(w, http.StatusInternalServerError, "Le mot de passe n'a pas pu être changé. Réessayez dans un instant.")
		return
	}
	if res.MatchedCount == 0 {
		// The account was deleted since the link was sent.
		writeError(w, http.StatusBadRequest, resetLinkDeadMessage)
		return
	}

	// Whoever held a session from before the reset, the person who forgot
	// the password or whoever made them need a new one, is out.
	h.revokeSessions(ctx, link.UserID)

	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

// resetMail is the mail that carries the link. It is not handed the token, only
// the link to put in its text: its headers (the Message-ID above all, which
// every relay logs) cannot carry any of it.
func resetMail(from, to, link string, now time.Time) []byte {
	return mailer.Build(mailer.Message{
		From:    from,
		To:      to,
		Subject: "Choisir un nouveau mot de passe Mailsorter",
		Text: "Bonjour,\r\n\r\n" +
			"Quelqu'un, vous sans doute, a demandé à changer le mot de passe du compte Mailsorter " + to + ".\r\n\r\n" +
			"Pour en choisir un nouveau, ouvrez ce lien. Il est valable 30 minutes et ne sert qu'une fois :\r\n\r\n" +
			link + "\r\n\r\n" +
			"Si vous n'avez rien demandé, ignorez ce mail : votre mot de passe ne change pas.\r\n",
		Date: now,
		ID:   mailer.MessageID(messageIDPart(), from),
	})
}

// randomToken draws n random bytes, URL-safe.
func randomToken(n int) (string, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// messageIDPart is the unique half of the mail's Message-ID, drawn apart from
// the token: every relay logs that header, and it must carry none of it.
func messageIDPart() string {
	part, err := randomToken(12)
	if err != nil {
		return strings.ReplaceAll(time.Now().UTC().Format("20060102150405.000000000"), ".", "")
	}
	return part
}

// resetTokenHash is what is stored for a token: a copy of the database must
// not hold a working link.
func resetTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// passwordProblem is the rule a new password follows, the register's: 8 bytes
// at least, 72 at most since bcrypt silently ignores what comes after.
func passwordProblem(password string) string {
	if len(password) < 8 {
		return "Le mot de passe doit comporter au moins 8 caractères."
	}
	if len(password) > 72 {
		return "Le mot de passe est trop long : 72 octets au plus (une lettre accentuée en compte deux)."
	}
	return ""
}
