package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/account"
	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// datasetCollection maps a logical user-data category to its backing collection.
// It is the one place that bridges the pure account.Dataset catalog to Mongo, so
// export and deletion share an identical, exhaustive view of a user's data.
func (h *Handler) datasetCollection(ds account.Dataset) *mongo.Collection {
	switch ds {
	case account.DatasetRules:
		return h.db.SortingRules()
	case account.DatasetProtectedSenders:
		return h.db.ProtectedSenders()
	case account.DatasetSnoozes:
		return h.db.Snoozes()
	case account.DatasetSuggestions:
		return h.db.AISuggestions()
	case account.DatasetSenderPrefs:
		return h.db.SenderPreferences()
	case account.DatasetSmartLabels:
		return h.db.SmartLabels()
	case account.DatasetUnsubscribes:
		return h.db.Unsubscribes()
	case account.DatasetUnsubscribeMails:
		return h.db.UnsubscribeMails()
	case account.DatasetUsage:
		return h.db.Usage()
	case account.DatasetActionLog:
		return h.db.ActionLog()
	case account.DatasetJobs:
		return h.db.AnalysisJobs()
	case account.DatasetSavedSearches:
		return h.db.SavedSearches()
	case account.DatasetEmails:
		return h.db.Emails()
	case account.DatasetLabels:
		return h.db.Labels()
	case account.DatasetMailAccounts:
		return h.db.MailAccounts()
	case account.DatasetAISettings:
		return h.db.AISettings()
	case account.DatasetWaitlist:
		return h.db.Waitlist()
	case account.DatasetPasswordResets:
		return h.db.PasswordResets()
	case account.DatasetRemoteImageSenders:
		return h.db.RemoteImageSenders()
	}
	return nil
}

// ExportAccount returns a single JSON document with everything Mailsorter stores
// about the caller: a redacted account profile plus every user-owned dataset.
// It is the data-portability half of the RGPD promise ("vos emails ne quittent
// jamais votre contrôle"): the mailbox itself lives in Gmail, but everything
// Mailsorter keeps a copy of or derived from it is handed back in the open,
// including the local mirror of the synced messages. OAuth tokens and Stripe IDs
// are stripped via account.RedactUser.
func (h *Handler) ExportAccount(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	export := map[string]interface{}{
		"exportedAt": time.Now().UTC(),
		"account":    account.RedactUser(h.loadUser(ctx, userEmail)),
		"settings":   h.userSettings(ctx, userEmail),
	}

	for _, ds := range account.Datasets() {
		coll := h.datasetCollection(ds)
		if coll == nil {
			continue
		}
		rows, err := h.dumpUserRows(ctx, coll, userEmail, account.SecretFields(ds)...)
		if err != nil {
			// A partial export is worse than none: it looks complete while
			// whole datasets are missing. Fail the entire request instead.
			log.Printf("export: dataset %q of %s could not be read: %v", string(ds), userEmail, err)
			writeError(w, http.StatusInternalServerError, "L'export a échoué : certaines données n'ont pas pu être lues, aucun fichier partiel n'est produit. Réessayez.")
			return
		}
		export[string(ds)] = rows
	}

	// Encode before writing any header: an encoding failure must still be a
	// clean 500, not a 200 with a truncated body.
	payload, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		log.Printf("export: could not encode the export of %s: %v", userEmail, err)
		writeError(w, http.StatusInternalServerError, "L'export a échoué. Réessayez.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"mailsorter-export-%s.json\"", time.Now().UTC().Format("2006-01-02")))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(payload); err != nil {
		log.Printf("export: could not write the response for %s: %v", userEmail, err)
	}
}

// dumpUserRows reads every document a user owns in a collection as raw bson, so
// the export is faithful regardless of the struct shape. Secrets only live on
// the user record (handled separately via RedactUser) and on the collections that
// name a field in account.SecretFields, stripped below. Returns an empty slice
// (not nil) so the JSON shows [] not null. A read failure is an error, never
// an empty slice: "you have nothing" and "we could not read" must not be
// indistinguishable in an export.
func (h *Handler) dumpUserRows(ctx context.Context, coll *mongo.Collection, userEmail string, secret ...string) ([]bson.M, error) {
	rows := make([]bson.M, 0)
	cursor, err := coll.Find(ctx, bson.M{"userId": userEmail})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, err
	}
	return redactRows(rows, secret...), nil
}

// redactRows strips the named BSON fields from every row, in place. Its own
// function because the export path itself is untestable here (dead Mongo).
func redactRows(rows []bson.M, secret ...string) []bson.M {
	for _, row := range rows {
		for _, field := range secret {
			delete(row, field)
		}
	}
	return rows
}

// loadUser fetches the caller's account record, or a minimal record carrying
// just the email when none is stored yet.
func (h *Handler) loadUser(ctx context.Context, userEmail string) models.User {
	var u models.User
	if err := h.db.Users().FindOne(ctx, bson.M{"email": userEmail}).Decode(&u); err != nil {
		return models.User{Email: userEmail}
	}
	return u
}

// DeleteAccount permanently erases everything Mailsorter stores about the caller:
// every user-owned dataset plus the account record itself. This is the
// right-to-erasure half of RGPD. It is intentionally irreversible; the frontend
// gates it behind an explicit typed confirmation. Gmail is never touched (the
// user's mailbox is theirs), and revoking Mailsorter's access is done by the
// user from their Google account. Returns per-dataset deletion counts so the
// action is auditable.
func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	// Kill the session first: after an erasure the old token must not
	// authenticate anymore, even while the deletions below are still running
	// (or fail and leave data behind, which the answer then reports).
	h.revokeSessions(ctx, userEmail)

	deleted := map[string]int64{}
	failed := map[string]string{}
	for _, ds := range account.Datasets() {
		coll := h.datasetCollection(ds)
		if coll == nil {
			continue
		}
		res, err := coll.DeleteMany(ctx, bson.M{"userId": userEmail})
		if err != nil {
			// A dataset whose deletion failed stays in the database: the
			// answer must say so, never report a clean "deleted" over it.
			log.Printf("delete account: dataset %q of %s could not be erased: %v", string(ds), userEmail, err)
			failed[string(ds)] = err.Error()
			continue
		}
		if res != nil {
			deleted[string(ds)] = res.DeletedCount
		}
	}

	// Finally remove the account record itself (keyed by email, not userId).
	if res, err := h.db.Users().DeleteMany(ctx, bson.M{"email": userEmail}); err != nil {
		log.Printf("delete account: account record of %s could not be erased: %v", userEmail, err)
		failed["account"] = err.Error()
	} else if res != nil {
		deleted["account"] = res.DeletedCount
	}

	if len(failed) > 0 {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"status":  "error",
			"error":   "Certaines données n'ont pas pu être effacées : elles figurent dans errors et sont toujours en place.",
			"errors":  failed,
			"deleted": deleted,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":  "deleted",
		"deleted": deleted,
	})
}
