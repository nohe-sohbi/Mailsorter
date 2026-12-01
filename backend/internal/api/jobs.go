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
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// The queue of analyses is the datastore, not the channel. A job is written
// "queued" in analysis_jobs and waits there until a worker claims it
// ("running"); h.jobQueue only hands the workers ids to try, and loses
// nothing that matters when it is full or when the process stops. That is
// what lets an analysis survive a restart (every deploy is one): before, the
// channel held the only trace of a waiting job, so a restart left it
// "queued" for ever, and one running at that moment "running" for ever, both
// polled by the inbox as an analysis that never ends. And a full channel no
// longer runs the job on a goroutine of its own, outside the workers: it
// waits its turn, so the AI provider never sees more than the workers.

// Job statuses, as GET /api/ai/jobs/{id} returns them.
const (
	jobQueued  = "queued"
	jobRunning = "running"
	jobDone    = "done"
	jobError   = "error"
)

// analysisJobCap bounds how many emails a single async job will process.
const analysisJobCap = 500

// analysisJobTimeout bounds one job, its analysis and its writes included.
const analysisJobTimeout = 10 * time.Minute

// jobPickupInterval is how often the workers are handed the jobs still
// waiting in the datastore: those the channel had no room for. A worker
// done with its job also looks, so a backlog does not wait for the tick.
const jobPickupInterval = time.Minute

// analysisRestartedMessage is the error of a job a restart stopped midway.
// Not run again on its own: part of it may already be applied, and the
// person decides whether to ask again.
const analysisRestartedMessage = "Analyse interrompue par un redémarrage du serveur. Relancez-la."

func (h *Handler) startAnalysisWorkers(n int) {
	for i := 0; i < n; i++ {
		go h.analysisWorker()
	}
	go func() {
		ticker := time.NewTicker(jobPickupInterval)
		defer ticker.Stop()
		for range ticker.C {
			h.queueWaitingAnalyses()
		}
	}()
}

func (h *Handler) analysisWorker() {
	for jobID := range h.jobQueue {
		h.processAnalysisJob(jobID)
		if len(h.jobQueue) == 0 {
			h.queueWaitingAnalyses()
		}
	}
}

// recoverAnalysisJobs is what a boot does with the jobs the previous process
// left behind, before any worker starts: a job it was running is over, said
// as interrupted; a job still waiting is handed to the workers. A datastore
// that does not answer is logged: the waiting jobs are picked up at the
// next tick.
func (h *Handler) recoverAnalysisJobs() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := h.db.AnalysisJobs().UpdateMany(ctx,
		bson.M{"status": jobRunning},
		bson.M{"$set": bson.M{"status": jobError, "error": analysisRestartedMessage, "updatedAt": time.Now()}})
	switch {
	case err != nil:
		log.Printf("analysis jobs: marking the ones the restart interrupted failed: %v", err)
	case res.ModifiedCount > 0:
		log.Printf("analysis jobs: %d interrupted by the restart", res.ModifiedCount)
	}
	h.queueWaitingAnalyses()
}

// queueWaitingAnalyses hands the workers the jobs still waiting in the
// datastore, oldest first, as many as the channel has room for, without
// blocking. An id already in the channel may be handed twice: the claim in
// processAnalysisJob runs it once.
func (h *Handler) queueWaitingAnalyses() {
	room := cap(h.jobQueue) - len(h.jobQueue)
	if room <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cursor, err := h.db.AnalysisJobs().Find(ctx, bson.M{"status": jobQueued},
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: 1}}).
			SetLimit(int64(room)).
			SetProjection(bson.M{"_id": 1}))
	if err != nil {
		log.Printf("analysis jobs: reading the waiting ones failed: %v", err)
		return
	}
	var waiting []struct {
		ID primitive.ObjectID `bson:"_id"`
	}
	if err := cursor.All(ctx, &waiting); err != nil {
		log.Printf("analysis jobs: reading the waiting ones failed: %v", err)
		return
	}
	for _, j := range waiting {
		select {
		case h.jobQueue <- j.ID.Hex():
		default:
			return
		}
	}
}

func (h *Handler) processAnalysisJob(jobID string) {
	objectID, err := primitive.ObjectIDFromHex(jobID)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), analysisJobTimeout)
	defer cancel()

	// Claimed, not just read: only a waiting job is run, and only once, by
	// whichever worker gets it first.
	var job models.AnalysisJob
	err = h.db.AnalysisJobs().FindOneAndUpdate(ctx,
		bson.M{"_id": objectID, "status": jobQueued},
		bson.M{"$set": bson.M{"status": jobRunning, "updatedAt": time.Now()}},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&job)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return // run by another worker, or not waiting any more
	}
	if err != nil {
		log.Printf("analysis job %s: claiming it failed: %v", jobID, err)
		return
	}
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
		final["status"] = jobError
		final["error"] = analysisInterruptedMessage
		switch {
		case errors.Is(runErr, errProtectedUnreadable):
			final["error"] = protectedUnreadableMessage
		case errors.Is(runErr, errMailboxChanged):
			final["error"] = mailboxChangedMessage
		}
		log.Printf("analysis job %s failed: %v", jobID, runErr)
	} else {
		final["status"] = jobDone
	}
	// On a context of its own: a job that used up its time still says how it
	// ended, rather than reading "running" for ever.
	endCtx, endCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer endCancel()
	h.updateJob(endCtx, objectID, final)
}

// analysisInterruptedMessage is the error of a job that stopped for a reason
// the person cannot act on.
const analysisInterruptedMessage = "Analyse interrompue. Réessayez."

func (h *Handler) updateJob(ctx context.Context, id primitive.ObjectID, set bson.M) {
	if _, err := h.db.AnalysisJobs().UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
		log.Printf("analysis job %s: saving its progress failed: %v", id.Hex(), err)
	}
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
		Status:    jobQueued,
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
		// The channel is full: the job waits in the datastore, and a worker
		// that runs dry, or the next pickup, hands it on (queueWaitingAnalyses).
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"jobId": jobID, "status": jobQueued})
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
