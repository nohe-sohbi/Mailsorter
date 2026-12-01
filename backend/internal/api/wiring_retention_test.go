//go:build acceptance

package api

// The retention sweep against what is in the inbox now, on the acceptance
// harness (a real MongoDB, the fake Gmail, a real IMAP server). Wiring, like
// wiring_imap_test.go: not in the report.
// `scripts/scenarios.sh -run '^TestAcceptance'` runs it, and so does CI.

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// An archive taken back by "Annuler" puts the mail back in the inbox: the
// sweep, which asks Gmail what the inbox holds (eraseGmailCopies), keeps its
// copy.
func TestAcceptance_RetentionKeepsTheCopyOfAnArchiveUndone(t *testing.T) {
	undos := []struct {
		name string
		undo func(app *testApp, id string)
	}{
		{"from the history", func(app *testApp, id string) { app.undoLast(id) }},
		{"right after, on a selection", func(app *testApp, id string) { app.batchUndo("archive", id) }},
	}
	for _, tc := range undos {
		t.Run(tc.name, func(t *testing.T) {
			app := newTestApp(t, &scenarioResult{theme: "hors rapport"})
			subject := "Commande d'il y a 100 jours"
			id := app.receivedDaysAgo(100, incoming{From: "Boutique <info@boutique.com>", Subject: subject})
			app.sync()
			app.act(id, "archive")
			tc.undo(app, id)
			if !app.gmail.inInbox(id) {
				t.Fatalf("the undo did not put %s back in the inbox: the test proves nothing", app.describe(id))
			}
			app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
			app.chooseRetention(90)

			app.housekeepingRuns()

			if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); !ok {
				t.Errorf("the sweep erased the copy of %s, archived then put back in the inbox by \"Annuler\"", app.describe(id))
			}
		})
	}
}

// A report over the Gmail API takes the mail out of the inbox and its wake
// brings it back: the copy follows both ways, so a mail back from "Plus tard"
// keeps its copy.
func TestAcceptance_RetentionKeepsTheCopyOfAReportWoken(t *testing.T) {
	app := newTestApp(t, &scenarioResult{theme: "hors rapport"})
	subject := "Facture d'il y a 100 jours"
	id := app.receivedDaysAgo(100, incoming{From: "Fournisseur <factures@fournisseur.fr>", Subject: subject})
	app.sync()
	app.snooze(id)
	if app.gmail.inInbox(id) {
		t.Fatalf("the report left %s in the inbox: the test proves nothing", app.describe(id))
	}
	app.timeComesForSnoozes()
	if !app.gmail.inInbox(id) {
		t.Fatalf("the wake did not bring %s back to the inbox: the test proves nothing", app.describe(id))
	}
	app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
	app.chooseRetention(90)

	app.housekeepingRuns()

	if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); !ok {
		t.Errorf("the sweep erased the copy of %s, back in the inbox from \"Plus tard\"", app.describe(id))
	}
}

// Over IMAP the row of a mail Mailsorter moved out is what "Annuler" brings
// back: the sweep keeps it while it left after the cutoff, and erases it once
// it left before. Both mails here were received 100 days ago.
func TestAcceptance_RetentionOnIMAPKeepsWhatAnnulerNeeds(t *testing.T) {
	app := newTestApp(t, &scenarioResult{theme: "hors rapport"})
	moi, uids := syncedIMAPInbox(app, bankStatement, shopOrder)
	moi.act(uids[0], "archive")
	moi.act(uids[1], "archive")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := time.Now()
	for uid, left := range map[string]time.Time{uids[0]: now.AddDate(0, 0, -100), uids[1]: now.AddDate(0, 0, -1)} {
		res, err := app.h.db.Emails().UpdateOne(ctx,
			bson.M{"userId": moi.email, "messageId": uid, "leftInbox": true},
			bson.M{"$set": bson.M{"receivedDate": now.AddDate(0, 0, -100), "leftAt": left}})
		if err != nil || res.MatchedCount != 1 {
			t.Fatalf("dating the row of %s back: matched %v, %v: the test proves nothing", uid, res, err)
		}
	}
	app.chooseRetentionAs(moi.token, moi.email, 90)

	app.housekeepingRuns()

	rows := func(uid string) int64 {
		n, err := app.h.db.Emails().CountDocuments(ctx, bson.M{"userId": moi.email, "messageId": uid})
		if err != nil {
			t.Fatalf("counting the rows of %s: %v", uid, err)
		}
		return n
	}
	if n := rows(uids[0]); n != 0 {
		t.Errorf("the row of a mail moved out 100 days ago is still stored (%d), want it erased", n)
	}
	if n := rows(uids[1]); n != 1 {
		t.Errorf("the row of a mail moved out yesterday, which \"Annuler\" needs, is stored %d time(s), want once", n)
	}
}

// The AI's analyses (the background jobs "Trier avec l'IA" leaves behind) go
// with the rest: one older than the retention is erased, a recent one stays.
func TestAcceptance_RetentionErasesOldAnalyses(t *testing.T) {
	app := newTestApp(t, &scenarioResult{theme: "hors rapport"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := time.Now()
	jobs := app.h.db.AnalysisJobs()
	for name, at := range map[string]time.Time{"old": now.AddDate(0, 0, -100), "recent": now.AddDate(0, 0, -10)} {
		if _, err := jobs.InsertOne(ctx, bson.M{"userId": scenarioUser, "status": "done", "name": name, "createdAt": at, "updatedAt": at}); err != nil {
			t.Fatalf("storing the %s analysis: %v", name, err)
		}
	}
	app.chooseRetention(90)

	app.housekeepingRuns()

	for name, want := range map[string]int64{"old": 0, "recent": 1} {
		n, err := jobs.CountDocuments(ctx, bson.M{"userId": scenarioUser, "name": name})
		if err != nil {
			t.Fatalf("counting the %s analysis: %v", name, err)
		}
		if n != want {
			t.Errorf("after the sweep with 90 days, the %s analysis is stored %d time(s), want %d", name, n, want)
		}
	}
}
