package api

import (
	"context"
	"log"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/mailbox"
	"github.com/nohe-sohbi/mailsorter/backend/internal/retention"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// What each person chose not to keep, erased: past their retention setting
// (internal/retention), their action history, the AI's analyses and
// proposals, and the copies of their mails that are no longer in the inbox.
// The default keeps everything, so this touches only the accounts that chose.
//
// A copy still in the inbox is never erased, however old the mail: over IMAP
// the copy IS what the inbox screen lists. What "still in the inbox" means
// depends on how the copy was made:
//   - over IMAP, a copy in the INBOX folder is in the inbox (an archived one
//     waiting there for "Annuler" is dropped by the sync itself);
//   - over the Gmail API, a copy whose stored labels carry INBOX is in the
//     inbox. Mailsorter keeps those labels right when it moves a mail itself
//     (gmailMailbox.ApplyAll). A mail archived from Gmail itself is not seen
//     leaving: the sync reads only the newest inbox mails, so it cannot tell
//     an old inbox mail from one gone elsewhere. Such a copy is kept: erasing
//     a copy the inbox still lists is the error that cannot be taken back,
//     keeping one too long is not. No date stands in for the label: the sync
//     does not touch an old inbox mail, and the reader rewrites a copy, so
//     neither says whether a mail left.
//
// A proposal of the AI still waiting for an answer is never erased either: it
// is on the screen, and the person may still apply it.

// retentionSweepInterval is how often the sweep runs. Erasing is not urgent:
// a day late changes nothing for the person, an hour is plenty.
const retentionSweepInterval = time.Hour

// retentionSweepTimeout bounds one sweep, every account included.

// suggestionPending is the status of a proposal still waiting for an answer.
const suggestionPending = "pending"
const retentionSweepTimeout = 5 * time.Minute

// The first sweep runs at boot: a redeploy every hour or so would otherwise
// keep the hourly tick from ever firing, and the screen promises "dans
// l'heure".
func (h *Handler) startRetentionLoop() {
	go func() {
		h.runRetentionSweep()
		ticker := time.NewTicker(retentionSweepInterval)
		defer ticker.Stop()
		for range ticker.C {
			h.runRetentionSweep()
		}
	}()
}

// runRetentionSweep erases, for every account that chose a retention, what is
// older than it. Each account and each collection fails alone: an error is
// logged and the rest goes on.
func (h *Handler) runRetentionSweep() {
	ctx, cancel := context.WithTimeout(context.Background(), retentionSweepTimeout)
	defer cancel()

	cursor, err := h.db.Users().Find(ctx,
		bson.M{"retentionDays": bson.M{"$gt": retention.Forever}},
		options.Find().SetProjection(bson.M{"email": 1, "retentionDays": 1}))
	if err != nil {
		log.Printf("retention: reading the accounts that chose a retention failed: %v", err)
		return
	}
	var accounts []struct {
		Email         string `bson:"email"`
		RetentionDays int    `bson:"retentionDays"`
	}
	if err := cursor.All(ctx, &accounts); err != nil {
		log.Printf("retention: reading the accounts that chose a retention failed: %v", err)
		return
	}

	now := time.Now()
	for _, acc := range accounts {
		if ctx.Err() != nil {
			return
		}
		cutoff, ok := retention.Cutoff(now, acc.RetentionDays)
		if !ok {
			continue
		}
		h.eraseOlderThan(ctx, acc.Email, cutoff)
	}
}

func (h *Handler) eraseOlderThan(ctx context.Context, userEmail string, cutoff time.Time) {
	old := bson.M{"userId": userEmail, "createdAt": bson.M{"$lt": cutoff}}
	answered := bson.M{"userId": userEmail, "createdAt": bson.M{"$lt": cutoff},
		"status": bson.M{"$ne": suggestionPending}}
	byDate := []struct {
		name   string
		coll   *mongo.Collection
		filter bson.M
	}{
		{"history", h.db.ActionLog(), old},
		{"analyses", h.db.AnalysisJobs(), old},
		{"answered proposals", h.db.AISuggestions(), answered},
	}
	for _, c := range byDate {
		if _, err := c.coll.DeleteMany(ctx, c.filter); err != nil {
			log.Printf("retention: erasing the old %s of %s failed: %v", c.name, userEmail, err)
		}
	}

	outOfInbox := bson.M{
		"userId":       userEmail,
		"receivedDate": bson.M{"$lt": cutoff},
		"$or": bson.A{
			// Over IMAP: a copy filed in another folder.
			bson.M{"folder": bson.M{"$nin": bson.A{"", string(mailbox.FolderInbox)}, "$exists": true}},
			// Over the Gmail API (no folder): without the INBOX label.
			bson.M{
				"$or":      bson.A{bson.M{"folder": bson.M{"$exists": false}}, bson.M{"folder": ""}},
				"labelIds": bson.M{"$ne": mailbox.GmailInboxLabel},
			},
		},
	}
	if _, err := h.db.Emails().DeleteMany(ctx, outOfInbox); err != nil {
		log.Printf("retention: erasing the old copies of %s failed: %v", userEmail, err)
	}
}
