package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// analysisJobCap bounds how many emails a single async job will process.
const analysisJobCap = 500

func (h *Handler) startAnalysisWorkers(n int) {
	for i := 0; i < n; i++ {
		go h.analysisWorker()
	}
}

func (h *Handler) analysisWorker() {
	for jobID := range h.jobQueue {
		h.processAnalysisJob(jobID)
	}
}

func (h *Handler) processAnalysisJob(jobID string) {
	objectID, err := primitive.ObjectIDFromHex(jobID)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	var job models.AnalysisJob
	if err := h.db.AnalysisJobs().FindOne(ctx, bson.M{"_id": objectID}).Decode(&job); err != nil {
		return
	}

	h.updateJob(ctx, objectID, bson.M{"status": "running", "updatedAt": time.Now()})
	if job.Mailbox != "" {
		// Run on the mailbox the ids were chosen on, or not at all
		// (errMailboxChanged, see generation.go).
		ctx = context.WithValue(ctx, screenMailboxKey{}, job.Mailbox)
	}

	onProgress := func(p analysisProgress) {
		h.updateJob(ctx, objectID, bson.M{
			"total":              p.Total,
			"processed":          p.Processed,
			"autoApplied":        p.AutoApplied,
			"suggestionsCreated": p.SuggestionsCreated,
			"cachedHits":         p.CachedHits,
			"updatedAt":          time.Now(),
		})
	}

	p, _, runErr := h.runAnalysis(ctx, job.UserID, job.EmailIDs, onProgress)

	final := bson.M{
		"total":              p.Total,
		"processed":          p.Processed,
		"autoApplied":        p.AutoApplied,
		"suggestionsCreated": p.SuggestionsCreated,
		"cachedHits":         p.CachedHits,
		"updatedAt":          time.Now(),
	}
	if runErr != nil {
		// What the screen shows, in French: why, when the person can do
		// something about it (the protected senders could not be read, the
		// mailbox changed), the
		// generic sentence otherwise. The cause is in the log.
		final["status"] = "error"
		final["error"] = analysisInterruptedMessage
		switch {
		case errors.Is(runErr, errProtectedUnreadable):
			final["error"] = protectedUnreadableMessage
		case errors.Is(runErr, errMailboxChanged):
			final["error"] = mailboxChangedMessage
		}
		log.Printf("analysis job %s failed: %v", jobID, runErr)
	} else {
		final["status"] = "done"
	}
	h.updateJob(ctx, objectID, final)
}

// recoverAnalysisJobs is what a boot does with the analyses the previous
// process left behind. Scaffold: not written yet.
func (h *Handler) recoverAnalysisJobs() {}

// queueWaitingAnalyses hands the workers the analyses still waiting in the
// datastore. Scaffold: not written yet.
func (h *Handler) queueWaitingAnalyses() {}

// analysisInterruptedMessage is the error of a job that stopped for a reason
// the person cannot act on.
const analysisInterruptedMessage = "Analyse interrompue. Réessayez."

func (h *Handler) updateJob(ctx context.Context, id primitive.ObjectID, set bson.M) {
	h.db.AnalysisJobs().UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set})
}

// EnqueueAnalyze creates an async analysis job and returns its id immediately,
// so the UI never blocks while hundreds of emails are processed.
func (h *Handler) EnqueueAnalyze(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	if !h.resolveAnalyzer(r.Context(), userEmail).Available() {
		writeError(w, http.StatusServiceUnavailable, "Aucune IA n'est configurée sur cette instance.")
		return
	}
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	var req models.AnalyzeEmailsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.EmailIDs) == 0 {
		writeError(w, http.StatusBadRequest, "No email IDs provided")
		return
	}
	if len(req.EmailIDs) > analysisJobCap {
		req.EmailIDs = req.EmailIDs[:analysisJobCap]
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	if h.quotaExceeded(ctx, userEmail) {
		writeError(w, http.StatusPaymentRequired, "Quota mensuel atteint. Passez à Pro pour continuer.")
		return
	}

	// The mailbox the ids are of, which the job runs on (refused here for a
	// screen loaded on another one).
	stamp := ""
	transport, account, err := h.transportFor(ctx, userEmail)
	switch {
	case err == nil:
		stamp = mailboxStamp(transport, account)
	case !errors.Is(err, errNoMailboxConnected):
		writeAuthError(w, err)
		return
	}
	job := models.AnalysisJob{
		UserID:    userEmail,
		Status:    "queued",
		Total:     len(req.EmailIDs),
		EmailIDs:  req.EmailIDs,
		Mailbox:   stamp,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	res, err := h.db.AnalysisJobs().InsertOne(ctx, job)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to create job")
		return
	}
	jobID := res.InsertedID.(primitive.ObjectID).Hex()

	select {
	case h.jobQueue <- jobID:
	default:
		// Queue saturated: run it on its own goroutine so it still completes.
		go h.processAnalysisJob(jobID)
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"jobId": jobID, "status": "queued"})
}

// GetJob returns the live status of an analysis job (polled by the client).
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	objectID, err := primitive.ObjectIDFromHex(mux.Vars(r)["id"])
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid job ID")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var job models.AnalysisJob
	if err := h.db.AnalysisJobs().FindOne(ctx, bson.M{"_id": objectID, "userId": userEmail}).Decode(&job); err != nil {
		writeError(w, http.StatusNotFound, "Job not found")
		return
	}

	writeJSON(w, http.StatusOK, job)
}
