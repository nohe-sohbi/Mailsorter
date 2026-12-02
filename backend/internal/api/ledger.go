package api

import (
	"context"
	"log"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
)

// Action ledger sources. Every mutating Gmail action is tagged with where it
// originated, so the activity recap can attribute work truthfully.
const (
	SourceDirect      = "direct"      // single explicit action from the reader/shortcuts
	SourceRule        = "rule"        // deterministic rule (manual apply or at-sync autopilot)
	SourceAI          = "ai"          // an AI suggestion the user applied
	SourceAIAuto      = "ai-auto"     // sender auto-pilot (preference auto-applied)
	SourceBulk        = "bulk"        // bulk action across a sender
	SourceSnooze      = "snooze"      // snooze out of / back into the inbox
	SourceUnsubscribe = "unsubscribe" // archive triggered by an unsubscribe sweep
	SourceUndo        = "undo"        // a reversal performed from the action history
)

// logAction appends one entry to the action ledger. Best-effort: a ledger
// failure must never break the underlying action, which is done by then, so
// the error is logged with what was not recorded, and the action goes on.
//
// Use logActionMeta instead whenever the caller already holds the message: the
// history is only useful if it says which email was acted on, and capturing the
// subject/sender at write time survives the email later leaving the local cache.
//
// gen is the generation of the mailbox the action was done on (see
// generation.go): mailSession.generation, "" over the Gmail API.
func (h *Handler) logAction(ctx context.Context, userEmail, gen, messageID, action, source string) {
	h.logActionMeta(ctx, userEmail, gen, messageID, action, source, "", "")
}

// logActionMeta is logAction with the email's human identity attached. Empty
// subject/from are stored as absent (omitempty) and resolved at read time by
// GetActionLog, so entries written before this existed still render.
func (h *Handler) logActionMeta(ctx context.Context, userEmail, gen, messageID, action, source, subject, from string) {
	h.logActionFiled(ctx, userEmail, gen, messageID, action, source, subject, from, "")
}

// logActionFiled is logActionMeta that also names where a "label" filed the
// mail (the label, or over IMAP its folder), which the history shows. Empty
// is stored as absent.
func (h *Handler) logActionFiled(ctx context.Context, userEmail, gen, messageID, action, source, subject, from, labelName string) {
	if action == "" || action == "keep" {
		return // nothing was mutated in Gmail
	}
	if _, err := h.db.ActionLog().InsertOne(ctx, models.ActionLog{
		UserID:     userEmail,
		MessageID:  messageID,
		Action:     action,
		Source:     source,
		Subject:    subject,
		From:       from,
		LabelName:  labelName,
		Generation: gen,
		CreatedAt:  time.Now(),
	}); err != nil {
		// Without this line, a history missing an action it did would leave
		// no trace anywhere.
		log.Printf("ledger: recording %s (%s) of message %s for %s failed: %v",
			action, source, messageID, userEmail, err)
	}
}
