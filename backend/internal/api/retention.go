package api

import (
	"context"
	"log"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/retention"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// What each person chose not to keep, erased: past their retention setting
// (internal/retention), their action history, the AI's analyses and the
// proposals they answered, and the copies of their mails that are no longer
// in the inbox. The default keeps everything, so this touches only the
// accounts that chose.
//
// A copy still in the inbox is never erased, however old the mail: over IMAP
// the copy IS what the inbox screen lists. What "no longer in the inbox"
// means depends on how the copy was made:
//   - over the Gmail API, Gmail does not list the mail in the inbox now. The
//     sweep asks it (gmail.InboxIDs) before erasing anything: the stored copy
//     cannot say, as the sync reads only the newest mails and a mail moved in
//     Gmail itself is never seen moving. When Gmail cannot be asked, no copy
//     of that account is erased: erasing the copy of a mail the inbox lists
//     cannot be undone, keeping one an hour longer can;
//   - over IMAP, the row of a mail Mailsorter moved out (leftInbox), once it
//     left before the cutoff. Before that it is what "Annuler" brings back,
//     and the sync itself drops it past undoWindow (30 days, never longer
//     than a retention one can choose).
//
// A proposal of the AI still waiting for an answer is never erased either: it
// is on the screen, and the person may still apply it.

// retentionSweepInterval is how often the sweep runs. Erasing is not urgent:
// a day late changes nothing for the person, an hour is plenty.
const retentionSweepInterval = time.Hour

// suggestionPending is the status of a proposal still waiting for an answer.
const suggestionPending = "pending"

// retentionAccountBound bounds the sweep of one account, the listing of its
// Gmail inbox included (retentionInboxListTimeout). Each account has its own,
// and there is no bound shared by every account: a few slow Gmail inboxes
// read first would otherwise use it up hour after hour, and the accounts
// after them would never see anything erased, their history included. The
// same rule as auto_sync.go: an account holds its own account that long,
// never the accounts after it.
const retentionAccountBound = 2 * time.Minute

// retentionReadTimeout bounds reading which accounts chose a retention.
const retentionReadTimeout = 30 * time.Second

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
	ctx, cancel := context.WithTimeout(context.Background(), retentionReadTimeout)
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
		cutoff, ok := retention.Cutoff(now, acc.RetentionDays)
		if !ok {
			continue
		}
		accountCtx, accountCancel := context.WithTimeout(context.Background(), retentionAccountBound)
		h.eraseOlderThan(accountCtx, acc.Email, cutoff)
		if accountCtx.Err() != nil {
			log.Printf("retention: the sweep of %s ran out of its %s; the rest waits for the next sweep", acc.Email, retentionAccountBound)
		}
		accountCancel()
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

	h.eraseIMAPCopies(ctx, userEmail, cutoff)
	h.eraseGmailCopies(ctx, userEmail, cutoff)
}

// eraseIMAPCopies erases the rows of mails Mailsorter moved out of the IMAP
// inbox before the cutoff.
func (h *Handler) eraseIMAPCopies(ctx context.Context, userEmail string, cutoff time.Time) {
	if _, err := h.db.Emails().DeleteMany(ctx, bson.M{
		"userId":       userEmail,
		"folder":       bson.M{"$exists": true, "$ne": ""},
		"receivedDate": bson.M{"$lt": cutoff},
		"leftInbox":    true,
		"leftAt":       bson.M{"$lt": cutoff},
	}); err != nil {
		log.Printf("retention: erasing the old copies of %s failed: %v", userEmail, err)
	}
}

// retentionInboxListTimeout bounds asking Gmail for one account's inbox.
const retentionInboxListTimeout = time.Minute

// retentionDeleteChunk is how many copies one delete names.
const retentionDeleteChunk = 500

// eraseGmailCopies erases the old Gmail copies whose mail Gmail does not list
// in the inbox now, and none when it cannot be asked.
func (h *Handler) eraseGmailCopies(ctx context.Context, userEmail string, cutoff time.Time) {
	old := bson.M{
		"userId":       userEmail,
		"receivedDate": bson.M{"$lt": cutoff},
		"$or":          bson.A{bson.M{"folder": bson.M{"$exists": false}}, bson.M{"folder": ""}},
	}
	cursor, err := h.db.Emails().Find(ctx, old, options.Find().SetProjection(bson.M{"messageId": 1}))
	if err != nil {
		log.Printf("retention: reading the old copies of %s failed: %v", userEmail, err)
		return
	}
	var rows []struct {
		MessageID string `bson:"messageId"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		log.Printf("retention: reading the old copies of %s failed: %v", userEmail, err)
		return
	}
	if len(rows) == 0 {
		return
	}

	client, err := h.gmailClientFor(ctx, userEmail)
	if err != nil {
		log.Printf("retention: keeping the old copies of %s, its mailbox cannot be asked: %v", userEmail, err)
		return
	}
	listCtx, cancel := context.WithTimeout(ctx, retentionInboxListTimeout)
	defer cancel()
	inbox, err := h.gmailService.InboxIDs(listCtx, client)
	if err != nil {
		log.Printf("retention: keeping the old copies of %s, its inbox could not be listed: %v", userEmail, err)
		return
	}

	gone := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.MessageID != "" && !inbox[r.MessageID] {
			gone = append(gone, r.MessageID)
		}
	}
	for start := 0; start < len(gone); start += retentionDeleteChunk {
		end := min(start+retentionDeleteChunk, len(gone))
		filter := bson.M{"messageId": bson.M{"$in": gone[start:end]}}
		for k, v := range old {
			filter[k] = v
		}
		if _, err := h.db.Emails().DeleteMany(ctx, filter); err != nil {
			log.Printf("retention: erasing the old copies of %s failed: %v", userEmail, err)
			return
		}
	}
}
