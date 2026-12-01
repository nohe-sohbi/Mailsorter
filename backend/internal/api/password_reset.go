package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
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
// (expiresAt, also a TTL index that clears the collection on its own).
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
	go h.sendResetLink(email)

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
}

// sendResetLink does the work behind ForgotPassword. Every failure is logged
// and nothing else: the person asking was already answered, and telling them
// would tell anyone whether the address exists.
func (h *Handler) sendResetLink(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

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

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		log.Printf("password reset: drawing a token failed: %v", err)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now()

	// One live link per account: asking again kills the previous one.
	if _, err := h.db.PasswordResets().DeleteMany(ctx, bson.M{"userId": email, "usedAt": bson.M{"$exists": false}}); err != nil {
		log.Printf("password reset: clearing earlier links failed: %v", err)
		return
	}
	if _, err := h.db.PasswordResets().InsertOne(ctx, models.PasswordReset{
		UserID:    email,
		TokenHash: resetTokenHash(token),
		ExpiresAt: now.Add(resetLinkTTL),
		CreatedAt: now,
	}); err != nil {
		log.Printf("password reset: storing the link failed: %v", err)
		return
	}

	link := strings.TrimRight(h.billing.AppBaseURL, "/") + "/reinitialiser?jeton=" + url.QueryEscape(token)
	from := h.resetMail.From
	message := mailer.Build(mailer.Message{
		From:    from,
		To:      email,
		Subject: "Choisir un nouveau mot de passe Mailsorter",
		Text: "Bonjour,\r\n\r\n" +
			"Quelqu'un, vous sans doute, a demandé à changer le mot de passe du compte Mailsorter " + email + ".\r\n\r\n" +
			"Pour en choisir un nouveau, ouvrez ce lien. Il est valable 30 minutes et ne sert qu'une fois :\r\n\r\n" +
			link + "\r\n\r\n" +
			"Si vous n'avez rien demandé, ignorez ce mail : votre mot de passe ne change pas.\r\n",
		Date: now,
		ID:   mailer.MessageID(token[:16], from),
	})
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
