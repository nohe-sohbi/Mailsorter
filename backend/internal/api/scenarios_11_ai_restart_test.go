//go:build acceptance

package api

// What becomes of an analysis in the background when the server restarts,
// and when the workers already have more than they can hold.
//
// "Trier avec l'IA" on more than 10 mails is an analysis in the background: a
// row in analysis_jobs, which the inbox follows until it ends (pollJob in
// Inbox.js), run by a pool of workers that live in the server's memory
// (jobs.go). Every deploy restarts the server. The restart is serverRestarts
// and the workers are workersRunQueuedAnalyses (acceptance_harness_test.go);
// the model's opinion is faked (acceptance_fakeai_test.go).

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// interruptedByRestart is what the inbox shows for an analysis a restart
// stopped half way: why it stopped, and that it is the person's to start
// again.
const interruptedByRestart = "Analyse interrompue par un redémarrage du serveur. Relancez-la."

// waitingWatch is how long the third sentence watches an analysis that must
// wait for its turn. One that leaves on its own does so within milliseconds;
// one that waits, as it should, costs the scenario this much.
const waitingWatch = time.Second

func TestScenarios_AIRestart(t *testing.T) {
	playScenarios(t, "Tes analyses IA vont au bout, même quand le serveur redémarre", []scenario{
		{
			phrase: "Une analyse IA encore en attente quand le serveur redémarre est faite après le redémarrage : ses propositions arrivent.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.ai.willSay("archive", 0.95)
				ids := app.receiveAndSync(offers(asyncSelection)...)
				jobID := app.analyzeInBackground(ids...)
				// No worker has taken it yet: it waits in their queue, which
				// the restart loses.
				if job := app.analysisAsShown(jobID); job["status"] != "queued" || app.ai.callCount() != 0 {
					app.fatalf("l'analyse de %d mails devrait encore être en attente quand le serveur redémarre, la boîte de réception la lit %s et l'IA a été consultée %d fois : le scénario ne prouve rien", len(ids), analysisStateWords(job), app.ai.callCount())
				}

				app.serverRestarts()
				app.workersRunQueuedAnalyses()

				app.expectProposalsArrived(jobID, ids, fmt.Sprintf("l'analyse de %d mails encore en attente quand le serveur a redémarré", len(ids)))
			},
		},
		{
			phrase: "Une analyse IA en cours quand le serveur redémarre est annoncée interrompue, avec un message qui invite à la relancer, au lieu de rester « en cours » pour toujours.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				ids := app.receiveAndSync(offers(asyncSelection)...)
				jobID := app.analyzeInBackground(ids...)
				app.workerStarted(jobID)

				app.serverRestarts()

				// What the inbox reads at its next look, right after the
				// boot, then once the workers have gone through what waits.
				what := fmt.Sprintf("l'analyse de %d mails en cours quand le serveur a redémarré", len(ids))
				if job := app.analysisAsShown(jobID); job["status"] != "error" || job["error"] != interruptedByRestart {
					app.failf("%s devrait être annoncée interrompue avec le message %q, la boîte de réception la lit %s", what, interruptedByRestart, analysisStateWords(job))
					return
				}
				app.workersRunQueuedAnalyses()
				if job := app.analysisAsShown(jobID); job["status"] != "error" || job["error"] != interruptedByRestart {
					app.failf("%s devrait rester annoncée interrompue avec le message %q une fois les workers passés, la boîte de réception la lit %s", what, interruptedByRestart, analysisStateWords(job))
				}
			},
		},
		{
			phrase: "Quand beaucoup d'analyses sont déjà en attente, la tienne attend son tour au lieu de partir à côté, puis elle est faite.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.ai.willSay("archive", 0.95)
				ids := app.receiveAndSync(offers(asyncSelection)...)
				waiting := app.queueAlreadyFull()

				before := app.ai.callCount()
				jobID := app.analyzeInBackground(ids...)
				if gave := app.leftOnItsOwn(jobID, before); gave != "" {
					app.failf("quand %d analyses sont déjà en attente, ton analyse de %d mails devrait attendre son tour, elle est partie à côté : %s", waiting, len(ids), gave)
					app.analysisEnds(jobID)
				}

				app.workersRunQueuedAnalyses()

				app.expectProposalsArrived(jobID, ids, fmt.Sprintf("ton analyse de %d mails, une fois son tour venu", len(ids)))
			},
		},
	})
}

// workerStarted is a worker of the pool taking this analysis: its number
// leaves the workers' queue, and its row reads "running", as
// processAnalysisJob writes it when it starts (jobs.go). It is the analysis
// "en cours" a restart finds: the old process stops there, and its row stays
// as it was written. No worker of the harness runs it, so nothing writes over
// that row after the restart but the new server.
func (a *testApp) workerStarted(jobID string) {
	a.t.Helper()
	select {
	case got := <-a.h.jobQueue:
		if got != jobID {
			a.fatalf("la file des workers devrait donner l'analyse %s, elle donne %s : le scénario ne prouve rien", jobID, got)
		}
	default:
		a.fatalf("l'analyse %s devrait attendre dans la file des workers, elle n'y est pas : le scénario ne prouve rien", jobID)
	}
	objectID, err := primitive.ObjectIDFromHex(jobID)
	if err != nil {
		a.fatalf("numéro d'analyse illisible %q : %v", jobID, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := a.h.db.AnalysisJobs().UpdateOne(ctx, bson.M{"_id": objectID},
		bson.M{"$set": bson.M{"status": "running", "updatedAt": time.Now()}}); err != nil {
		a.fatalf("démarrage de l'analyse %s par un worker : %v", jobID, err)
	}
	if job := a.analysisAsShown(jobID); job["status"] != "running" {
		a.fatalf("l'analyse prise par un worker devrait être en cours, la boîte de réception la lit %s : le scénario ne prouve rien", analysisStateWords(job))
	}
}

// queueAlreadyFull is many other people's analyses waiting for the workers,
// as many as their queue still holds: each one a row as EnqueueAnalyze writes
// it (jobs.go), a minute older than whatever the scenario asks next, and its
// number in the queue. It returns how many there are. What becomes of them is
// not the sentence's: the harness knows none of those people, so their
// analyses end in an error.
func (a *testApp) queueAlreadyFull() int {
	a.t.Helper()
	n := cap(a.h.jobQueue) - len(a.h.jobQueue)
	at := time.Now().Add(-time.Minute)
	jobs := make([]interface{}, 0, n)
	for i := 1; i <= n; i++ {
		jobs = append(jobs, models.AnalysisJob{
			UserID:    fmt.Sprintf("personne%d@exemple.fr", i),
			Status:    "queued",
			Total:     1,
			EmailIDs:  []string{fmt.Sprintf("mail-de-personne%d", i)},
			Mailbox:   "gmail",
			CreatedAt: at,
			UpdatedAt: at,
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := a.h.db.AnalysisJobs().InsertMany(ctx, jobs)
	if err != nil {
		a.fatalf("enregistrement des %d analyses déjà en attente : %v", n, err)
	}
	for _, id := range res.InsertedIDs {
		oid, ok := id.(primitive.ObjectID)
		if !ok {
			a.fatalf("numéro illisible pour une des analyses déjà en attente : %v", id)
		}
		select {
		case a.h.jobQueue <- oid.Hex():
		default:
			a.fatalf("la file des workers est pleine avant d'avoir reçu les %d analyses déjà en attente : le scénario ne prouve rien", n)
		}
	}
	if len(a.h.jobQueue) != cap(a.h.jobQueue) || n == 0 {
		a.fatalf("la file des workers devrait être pleine (%d analyses), elle en tient %d : le scénario ne prouve rien", cap(a.h.jobQueue), len(a.h.jobQueue))
	}
	return n
}

// leftOnItsOwn watches this analysis for waitingWatch, as the inbox follows
// it, while no worker runs. It returns what gave it away if it did not wait:
// the AI asked about the mails (more calls than aiCallsBefore), or the
// analysis no longer read "queued". "" when it waited.
func (a *testApp) leftOnItsOwn(jobID string, aiCallsBefore int) string {
	a.t.Helper()
	deadline := time.Now().Add(waitingWatch)
	for {
		if n := a.ai.callCount() - aiCallsBefore; n > 0 {
			return fmt.Sprintf("l'IA a déjà été consultée %d fois", n)
		}
		if job := a.analysisAsShown(jobID); job["status"] != "queued" {
			return fmt.Sprintf("la boîte de réception la lit déjà %s", analysisStateWords(job))
		}
		if time.Now().After(deadline) {
			return ""
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// analysisEnds waits, up to 30 s, for an analysis that left on its own to
// end: it would otherwise still be writing while the workers run, or into the
// database the scenario drops.
func (a *testApp) analysisEnds(jobID string) {
	a.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		job := a.analysisAsShown(jobID)
		if job["status"] == "done" || job["status"] == "error" {
			return
		}
		if time.Now().After(deadline) {
			a.fatalf("l'analyse %s partie à côté des workers ne se termine pas en 30 s, la boîte de réception la lit %s", jobID, analysisStateWords(job))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// expectProposalsArrived checks that this analysis in the background went to
// its end and that its proposals arrived: the inbox reads it "done", and the
// triage plan it then loads again proposes what the AI said (archive) for
// every one of these mails. what names the analysis in a failure.
func (a *testApp) expectProposalsArrived(jobID string, ids []string, what string) {
	a.t.Helper()
	if job := a.analysisAsShown(jobID); job["status"] != "done" {
		a.failf("%s devrait être faite, la boîte de réception la lit %s", what, analysisStateWords(job))
	}
	proposed := map[string]string{}
	for _, s := range a.triagePlan() {
		proposed[s.EmailID] = s.Action
	}
	var missing []string
	for _, id := range ids {
		if proposed[id] != "archive" {
			missing = append(missing, a.describe(id))
		}
	}
	switch {
	case len(missing) == len(ids):
		a.failf("après %s, le plan de l'IA devrait proposer d'archiver chacun des %d mails, il ne le propose pour aucun d'entre eux", what, len(ids))
	case len(missing) > 0:
		a.failf("après %s, le plan de l'IA devrait proposer d'archiver chacun des %d mails, il ne le propose pas pour %d d'entre eux : %s", what, len(ids), len(missing), strings.Join(missing, ", "))
	}
}

// analysisStatusWords says an analysis' status the way the sentences say it.
var analysisStatusWords = map[string]string{
	"queued":  "en attente",
	"running": "en cours",
	"done":    "faite",
	"error":   "interrompue",
}

// analysisStateWords is where an analysis stands, in words, for a failure:
// its status as the sentences say it and as the server sends it, and the
// message the inbox shows, if any.
func analysisStateWords(job map[string]interface{}) string {
	status, _ := job["status"].(string)
	s := fmt.Sprintf("« %s »", status)
	if w, ok := analysisStatusWords[status]; ok {
		s = w + " " + s
	}
	if msg, _ := job["error"].(string); msg != "" {
		s += fmt.Sprintf(", avec le message %q", msg)
	}
	return s
}
