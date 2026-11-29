// Package auth issues and verifies the stateless, HMAC-signed credentials that
// secure Mailsorter: short-lived session tokens that identify a logged-in user,
// and one-time OAuth state values that protect the login flow against CSRF.
//
// Everything is self-contained (no external dependency, no server-side session
// store): a token carries its own payload and a signature derived from the
// server's secret, so any tampering or expiry is detected on verification.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Default lifetimes. Sessions are long-lived (the browser keeps the token in
// localStorage); OAuth state is single-use and must be consumed quickly.
const (
	DefaultSessionTTL = 30 * 24 * time.Hour
	DefaultStateTTL   = 10 * time.Minute
)

var (
	ErrMalformedToken = errors.New("auth: malformed token")
	ErrBadSignature   = errors.New("auth: invalid signature")
	ErrExpired        = errors.New("auth: token expired")
	// ErrRevoked marks a well-formed, unexpired token the account revoked after
	// it was issued (logout, account deletion, credential change).
	ErrRevoked = errors.New("auth: token revoked")
)

// Manager signs and verifies tokens with a key derived from the server secret.
type Manager struct {
	sessionKey []byte
	stateKey   []byte
	sessionTTL time.Duration
	stateTTL   time.Duration
}

// NewManager derives independent signing keys from the master secret so that a
// session token can never be replayed as an OAuth state (or vice versa).
func NewManager(masterSecret string) *Manager {
	return &Manager{
		sessionKey: deriveKey(masterSecret, "mailsorter-session-v1"),
		stateKey:   deriveKey(masterSecret, "mailsorter-oauth-state-v1"),
		sessionTTL: DefaultSessionTTL,
		stateTTL:   DefaultStateTTL,
	}
}

func deriveKey(masterSecret, label string) []byte {
	sum := sha256.Sum256([]byte(label + "|" + masterSecret))
	return sum[:]
}

// IssueSession returns a signed token that authenticates the given email until
// it expires. The token is safe to hand to the browser: it reveals the email
// but cannot be forged without the server secret. The payload also carries the
// issue time, so the server can refuse tokens issued before a revocation (see
// VerifySessionClaims).
func (m *Manager) IssueSession(email string) string {
	now := time.Now()
	exp := now.Add(m.sessionTTL).Unix()
	// iat is nanosecond-precision: a revocation and a re-issue inside the same
	// second must stay distinguishable, or a fresh token would be refused
	// alongside the revoked one.
	payload := email + "|" + strconv.FormatInt(now.UnixNano(), 10) + "|" + strconv.FormatInt(exp, 10)
	return sign(m.sessionKey, payload)
}

// VerifySession validates a session token and returns the email it carries.
func (m *Manager) VerifySession(token string) (string, error) {
	email, _, err := m.VerifySessionClaims(token)
	return email, err
}

// VerifySessionClaims validates a session token and returns the email it
// carries together with the instant it was issued. The issue time is what lets
// a server-side revocation (logout, account deletion, credential change) refuse
// tokens minted before it, even though they are not expired yet.
func (m *Manager) VerifySessionClaims(token string) (email string, issuedAt time.Time, err error) {
	payload, err := verify(m.sessionKey, token)
	if err != nil {
		return "", time.Time{}, err
	}
	// payload = email|iat|exp (legacy tokens are email|exp, with no iat).
	// Email cannot contain '|', so the expiry is after the last one.
	sep := strings.LastIndex(payload, "|")
	if sep < 0 {
		return "", time.Time{}, ErrMalformedToken
	}
	rest, expStr := payload[:sep], payload[sep+1:]
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil {
		return "", time.Time{}, ErrMalformedToken
	}
	if time.Now().Unix() > exp {
		return "", time.Time{}, ErrExpired
	}
	email = rest
	if sep2 := strings.LastIndex(rest, "|"); sep2 >= 0 {
		email, rest = rest[:sep2], rest[sep2+1:]
		if iat, err := strconv.ParseInt(rest, 10, 64); err == nil {
			issuedAt = time.Unix(0, iat)
		}
	}
	if email == "" {
		return "", time.Time{}, ErrMalformedToken
	}
	return email, issuedAt, nil
}

// IssueState returns a single-use, expiring value to round-trip through Google's
// OAuth flow. Because it is signed, the callback can trust it without storing
// anything server-side.
func (m *Manager) IssueState() string {
	return m.IssueStateFor("")
}

// IssueStateFor optionally embeds an account email to bind the OAuth callback
// to an existing authenticated user session.
func (m *Manager) IssueStateFor(userEmail string) string {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		// Fall back to a time-seeded nonce; signature still guarantees integrity.
		nonce = []byte(strconv.FormatInt(time.Now().UnixNano(), 10))
	}
	exp := time.Now().Add(m.stateTTL).Unix()
	payload := hex.EncodeToString(nonce) + "|" + strconv.FormatInt(exp, 10)
	if userEmail != "" {
		payload += "|" + userEmail
	}
	return sign(m.stateKey, payload)
}

// VerifyState reports whether an OAuth state value is authentic and unexpired.
func (m *Manager) VerifyState(state string) error {
	_, err := m.VerifyStateEmail(state)
	return err
}

// VerifyStateEmail validates an OAuth state value and returns any embedded account email.
func (m *Manager) VerifyStateEmail(state string) (string, error) {
	payload, err := verify(m.stateKey, state)
	if err != nil {
		return "", err
	}
	parts := strings.Split(payload, "|")
	if len(parts) < 2 {
		return "", ErrMalformedToken
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", ErrMalformedToken
	}
	if time.Now().Unix() > exp {
		return "", ErrExpired
	}
	if len(parts) >= 3 {
		return parts[2], nil
	}
	return "", nil
}

// sign encodes payload and appends a base64url HMAC-SHA256 signature.
// Format: base64url(payload) "." base64url(signature)
func sign(key []byte, payload string) string {
	enc := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return enc + "." + sig
}

// verify checks the signature in constant time and returns the decoded payload.
func verify(key []byte, token string) (string, error) {
	dot := strings.IndexByte(token, '.')
	if dot <= 0 || dot == len(token)-1 {
		return "", ErrMalformedToken
	}
	encPayload, encSig := token[:dot], token[dot+1:]

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(encPayload))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expectedSig), []byte(encSig)) {
		return "", ErrBadSignature
	}

	payload, err := base64.RawURLEncoding.DecodeString(encPayload)
	if err != nil {
		return "", ErrMalformedToken
	}
	return string(payload), nil
}
