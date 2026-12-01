//go:build acceptance

package api

// The retention sweep against the labels Mailsorter keeps on a stored Gmail
// copy, on the acceptance harness (a real MongoDB, the fake Gmail). Wiring,
// like wiring_imap_test.go: not in the report.
// `scripts/scenarios.sh -run '^TestAcceptance'` runs it, and so does CI.

import (
	"testing"
)

// An archive taken back by "Annuler" puts the mail back in the inbox: its copy
// must read as in the inbox again (gmailMailbox.keepCopyLabels on the undo),
// or the sweep erases the copy of a mail the inbox lists.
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
