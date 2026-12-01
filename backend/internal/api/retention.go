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
//   - over the Gmail API, a copy carrying the INBOX label is in the inbox,
//     unless no sync has refreshed it since the cutoff: the sync rewrites
//     every inbox copy (createdAt), so one it no longer touches has left the
//     inbox, archived from Mailsorter or elsewhere, even with its old label.

// retentionSweepInterval is how often the sweep runs. Erasing is not urgent:
// a day late changes nothing for the person, an hour is plenty.
const retentionSweepInterval = time.Hour

// retentionSweepTimeout bounds one sweep, every account included.
const retentionSweepTimeout = 5 * time.Minute

func (h *Handler) startRetentionLoop() {
	go func() {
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
	byDate := []struct {
		name string
		coll *mongo.Collection
	}{
		{"history", h.db.ActionLog()},
		{"analyses", h.db.AnalysisJobs()},
		{"proposals", h.db.AISuggestions()},
	}
	for _, c := range byDate {
		if _, err := c.coll.DeleteMany(ctx, bson.M{"userId": userEmail, "createdAt": bson.M{"$lt": cutoff}}); err != nil {
			log.Printf("retention: erasing the old %s of %s failed: %v", c.name, userEmail, err)
		}
	}

	outOfInbox := bson.M{
		"userId":       userEmail,
		"receivedDate": bson.M{"$lt": cutoff},
		"$or": bson.A{
			// Over IMAP: a copy filed in another folder.
			bson.M{"folder": bson.M{"$nin": bson.A{"", string(mailbox.FolderInbox)}, "$exists": true}},
			// Over the Gmail API (no folder): without the INBOX label, or not
			// refreshed by any sync since the cutoff.
			bson.M{
				"$and": bson.A{
					bson.M{"$or": bson.A{bson.M{"folder": bson.M{"$exists": false}}, bson.M{"folder": ""}}},
					bson.M{"$or": bson.A{
						bson.M{"labelIds": bson.M{"$ne": mailbox.GmailInboxLabel}},
						bson.M{"createdAt": bson.M{"$lt": cutoff}},
					}},
				},
			},
		},
	}
	if _, err := h.db.Emails().DeleteMany(ctx, outOfInbox); err != nil {
		log.Printf("retention: erasing the old copies of %s failed: %v", userEmail, err)
	}
}
