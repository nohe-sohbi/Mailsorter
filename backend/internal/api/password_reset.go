package api

import "github.com/nohe-sohbi/mailsorter/backend/internal/provider"

// ResetMailConfig is where the instance sends a password reset link from: an
// SMTP server of the operator's (SMTP_* env vars), not a user's mailbox, since
// the person asking is by definition not signed in.
type ResetMailConfig struct {
	Endpoint provider.Endpoint
	Username string
	Password string
	From     string
}
