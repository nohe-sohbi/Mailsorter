package api

import (
	"context"
	"net/http"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/account"
	"github.com/nohe-sohbi/mailsorter/backend/internal/activity"
	"github.com/nohe-sohbi/mailsorter/backend/internal/digest"
	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
	"github.com/nohe-sohbi/mailsorter/backend/internal/retention"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// FreeMonthlyLimit is how many AI-analyzed emails a free account of the hosted
// service gets per month. A self-hosted instance has no cap (analysisCapFor).
// Cache hits and sender auto-pilot do NOT count against it.
const FreeMonthlyLimit = 200

func currentPeriod() string { return time.Now().UTC().Format("2006-01") }

func (h *Handler) getUsage(ctx context.Context, userEmail string) int {
	var doc struct {
		Analyzed int `bson:"analyzed"`
	}
	if err := h.db.Usage().FindOne(ctx, bson.M{"userId": userEmail, "period": currentPeriod()}).Decode(&doc); err != nil {
		return 0
	}
	return doc.Analyzed
}

func (h *Handler) incrUsage(ctx context.Context, userEmail string, n int) {
	if n <= 0 {
		return
	}
	h.db.Usage().UpdateOne(ctx,
		bson.M{"userId": userEmail, "period": currentPeriod()},
		bson.M{"$inc": bson.M{"analyzed": n}, "$set": bson.M{"updatedAt": time.Now()}},
		options.Update().SetUpsert(true),
	)
}

// analysisCapFor is how many AI analyses an account may run this month, or -1 for
// no cap. Only free accounts of the hosted service are capped. Installed at
// home, the operator pays for its own key or runs its own model, so there is
// nothing to ration, whatever the plan field says. Pure: the edition and the
// plan are read by the caller.
func analysisCapFor(edition provider.Edition, plan string) int {
	if edition == provider.EditionSelfHosted || plan == PlanPro {
		return -1
	}
	return FreeMonthlyLimit
}

// quotaExceeded is true only for capped accounts that have spent their monthly
// budget. See analysisCapFor for who is capped.
func (h *Handler) quotaExceeded(ctx context.Context, userEmail string) bool {
	limit := analysisCapFor(Edition, h.getPlan(ctx, userEmail))
	return limit >= 0 && h.getUsage(ctx, userEmail) >= limit
}

// GetUsage reports this month's AI usage against the plan's limit.
func (h *Handler) GetUsage(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	used := h.getUsage(ctx, userEmail)
	plan := h.getPlan(ctx, userEmail)
	limit := analysisCapFor(Edition, plan) // -1: no cap

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"used":      used,
		"limit":     limit,
		"period":    currentPeriod(),
		"plan":      plan,
		"billingOn": h.billingEnabled(),
	})
}

// GetProfile returns the caller's account record for the profile screen.
//
// It reuses account.RedactUser, the same projection the RGPD export goes
// through, so the page can never surface an OAuth token or a Stripe identifier
// by accident: there is one definition of "what is safe to show about an
// account", and both callers share it.
func (h *Handler) GetProfile(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	writeJSON(w, http.StatusOK, account.RedactUser(h.loadUser(ctx, userEmail)))
}

// billingEnabled reports whether paid checkout is actually wired up. Both the
// authenticated usage payload and the public instance status answer from here,
// so a logged-out visitor and a logged-in user never disagree about whether
// Pro can be bought yet.
func (h *Handler) billingEnabled() bool {
	return h.billing.Client != nil && h.billing.PriceID != ""
}

// autoApplyRulesEnabled reports whether the user opted into running their
// deterministic rules automatically on every sync.
func (h *Handler) autoApplyRulesEnabled(ctx context.Context, userEmail string) bool {
	return h.userSettings(ctx, userEmail).AutoApplyRules
}

// userSettings loads the caller's tunable settings, applying the server default
// digest hour when the user has not picked one (see digestHourOf).
func (h *Handler) userSettings(ctx context.Context, userEmail string) models.UserSettings {
	var doc struct {
		AutoApplyRules  bool `bson:"autoApplyRules"`
		AutoSyncEnabled bool `bson:"autoSyncEnabled"`
		DigestEnabled   bool `bson:"digestEnabled"`
		DigestHourUTC   *int `bson:"digestHourUTC"`
		RetentionDays   int  `bson:"retentionDays"`
	}
	if err := h.db.Users().FindOne(ctx, bson.M{"email": userEmail}).Decode(&doc); err != nil {
		return models.UserSettings{DigestHourUTC: defaultDigestHour()}
	}
	hour := digestHourOf(doc.DigestHourUTC)
	return models.UserSettings{
		AutoApplyRules:  doc.AutoApplyRules,
		AutoSyncEnabled: doc.AutoSyncEnabled,
		DigestEnabled:   doc.DigestEnabled,
		DigestHourUTC:   hour,
		RetentionDays:   doc.RetentionDays,
	}
}

// GetSettings returns the caller's tunable account settings.
func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	writeJSON(w, http.StatusOK, h.userSettings(ctx, userEmail))
}

// UpdateSettings persists the caller's tunable account settings. It merges only
// the fields the client actually sent (each is a pointer): the Rules screen can
// toggle autoApplyRules and the digest card can change the digest hour without
// either silently resetting the other, the bug a full-document overwrite caused.
func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	var in models.SettingsUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	// Refused before anything is written: a duration nobody can pick on the
	// screen is a client error, and silently keeping another value would
	// erase on a schedule the person never chose.
	if in.RetentionDays != nil && !retention.Valid(*in.RetentionDays) {
		writeError(w, http.StatusBadRequest, "Durée de conservation invalide : 30 jours, 90 jours, 1 an ou toujours.")
		return
	}

	set := bson.M{"updatedAt": time.Now()}
	if in.AutoApplyRules != nil {
		set["autoApplyRules"] = *in.AutoApplyRules
	}
	if in.AutoSyncEnabled != nil {
		set["autoSyncEnabled"] = *in.AutoSyncEnabled
	}
	if in.DigestEnabled != nil {
		set["digestEnabled"] = *in.DigestEnabled
	}
	if in.DigestHourUTC != nil {
		// A digest hour must be a valid hour of day; fall back to the server default.
		hour := *in.DigestHourUTC
		if hour < 0 || hour > 23 {
			hour = defaultDigestHour()
		}
		set["digestHourUTC"] = hour
	}
	if in.RetentionDays != nil {
		set["retentionDays"] = *in.RetentionDays
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	if in.AutoApplyRules != nil && *in.AutoApplyRules {
		// When it is turned on, from off only: saving it on again moves
		// nothing. Over IMAP the sync sorts on its own the mails received
		// after it (syncRulesFor), never the ones already there.
		if _, err := h.db.Users().UpdateOne(ctx,
			bson.M{"email": userEmail, "autoApplyRules": bson.M{"$ne": true}},
			bson.M{"$set": bson.M{"autoApplyRulesSince": time.Now()}},
		); err != nil {
			writeError(w, http.StatusInternalServerError, "Impossible d'enregistrer les réglages.")
			return
		}
	}
	if _, err := h.db.Users().UpdateOne(ctx,
		bson.M{"email": userEmail},
		bson.M{"$set": set},
	); err != nil {
		writeError(w, http.StatusInternalServerError, "Impossible d'enregistrer les réglages.")
		return
	}

	// Return the full, merged settings so the client reflects the true state.
	writeJSON(w, http.StatusOK, h.userSettings(ctx, userEmail))
}

// GetActivity returns triage activity for the last 7 days from the action
// ledger: a per-day series plus breakdowns by action and by source. Reading the
// ledger (rather than only applied AI suggestions) means the recap now counts
// every mutation (direct actions, rules, bulk sweeps, snoozes, unsubscribes)
// not just the ones the AI suggested.
func (h *Handler) GetActivity(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	summary, err := h.activitySummary(ctx, userEmail)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load activity")
		return
	}

	writeJSON(w, http.StatusOK, summary)
}

// activitySummary loads the trailing-7-day action ledger for a user and folds
// it into the recap. Shared by GetActivity and GetDigest so both render from
// the exact same numbers.
func (h *Handler) activitySummary(ctx context.Context, userEmail string) (activity.Summary, error) {
	since := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -6)

	cursor, err := h.db.ActionLog().Find(ctx, bson.M{
		"userId":    userEmail,
		"createdAt": bson.M{"$gte": since},
	}, options.Find().SetLimit(20000))
	if err != nil {
		return activity.Summary{}, err
	}
	defer cursor.Close(ctx)

	var logs []models.ActionLog
	if err := cursor.All(ctx, &logs); err != nil {
		return activity.Summary{}, err
	}

	rows := make([]activity.Row, 0, len(logs))
	for _, l := range logs {
		rows = append(rows, activity.Row{At: l.CreatedAt, Action: l.Action, Source: l.Source})
	}
	return activity.Summarize(rows, time.Now()), nil
}

// GetDigest renders the same 7-day recap as GetActivity into a ready-to-send
// email digest (subject + plain-text body + HTML body). This is the "Digest
// quotidien par email" content, exposed as a preview endpoint; the same payload
// is sent for real by the background digest scheduler (startDigestLoop) via the
// wired gmail.send scope.
func (h *Handler) GetDigest(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	summary, err := h.activitySummary(ctx, userEmail)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load activity")
		return
	}

	// The preview is the email as it will be sent, theme included.
	writeJSON(w, http.StatusOK, digest.RenderStyle(summary, time.Now(), digestStyle()))
}
