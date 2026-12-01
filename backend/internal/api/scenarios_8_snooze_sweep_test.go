//go:build acceptance

package api

// The snooze sweep, when one mailbox does not answer.
//
// One background sweep brings back the reports of every account whose hour
// has come (wakeDueSnoozes, snooze.go, every minute). A mailbox out of reach
// must hold back neither the others' reports nor its own, once it answers
// again. These sentences are the hosted service's case: several people, each
// with an IMAP mailbox at a provider of their own, and one provider down.
//
// "Ne répond plus" is a provider that fails every mail program, Mailsorter
// and the person's own alike, in one of three ways (outages,
// acceptance_outage_test.go): it hangs up before a word; or it takes LOGIN
// and lists its folders, then hangs up at the first folder opened; or, from
// there, it says nothing more. The app meets no session in the first, a
// session whose connection drops in the second, a session that waits in the
// third. Each sentence is played once per way, each on an app of its own
// (inEachOutage), and is OK only when it holds for all three. Not a password
// refused, which gives the reports up and is another matter.
//
// "À l'heure" is the sweep that runs at the hour, once, as in the sentences
// of scenarios_1_imap_snooze_test.go. That sweep is also the first to meet
// the silent mailbox, as a sweep is right after the app restarts, or each
// time the app tries that mailbox again: what the app learns of it at that
// sweep cannot be what lets the others' reports through on time. It runs
// with the time the app gives each mailbox (snoozeAccountBound): a mailbox
// silent once open holds that sweep that long, and your mail must still come
// back in it.
//
// "Dès qu'elle répond de nouveau" is the sweep's next pass once her mailbox
// answers again: the sweep runs every minute (startSnoozeLoop), so the
// scenario lets that minute pass (timePasses), and no more, before the pass
// that must bring the mails back.

import (
	"fmt"
	"testing"
	"time"
)

// silentOwner is the other person, whose mailbox stops answering.
const silentOwner = "camille@exemple.org"

// silentOwnerReports is how many of her reports wait for their hour while her
// mailbox does not answer: more than one pass of the sweep reads (200, in
// wakeDueSnoozes).
const silentOwnerReports = 250

// silentBoxMails are the mails she reports through the app, in the sentence
// about her own reports.
var silentBoxMails = []incoming{
	{From: "Pharmacie <contact@pharmacie.fr>", Subject: "Votre ordonnance est prête"},
	{From: "Mairie <etat-civil@mairie.fr>", Subject: "Votre rendez-vous en mairie"},
	{From: "Garage <atelier@garage.fr>", Subject: "Votre voiture est réparée"},
}

func TestScenarios_SnoozeSweep(t *testing.T) {
	playScenarios(t, "Tes reports reviennent, même quand une autre boîte flanche", []scenario{
		{
			phrase: "Quand la boîte d'une autre personne ne répond plus et qu'elle a 250 mails reportés à réveiller, ton mail reporté revient quand même dans ta boîte de réception à l'heure.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.inEachOutage(func(app *testApp, way outage) {
					// The other person: her reports made for a minute from
					// now, before yours, then an hour goes by. Their hour is
					// an hour past when yours comes, so the sweep finds hers
					// first, whether it reads the reports in the order they
					// were made or in the order of their hours.
					elle, line := app.imapPersonOnLine(silentOwner)
					elle.reportsWaiting(silentOwnerReports, time.Now().Add(time.Minute))
					app.timePasses(time.Hour)
					if due := elle.reportsDue(); due != silentOwnerReports {
						app.fatalf("%s devrait avoir %d mails reportés à réveiller, elle en a %d : le scénario ne prouve rien", silentOwner, silentOwnerReports, due)
					}
					// Her provider goes down, in this way.
					line.stopsAnswering(way)

					// You report a mail.
					moi, uids := syncedIMAPInbox(app, bankStatement, shopOrder)
					reportedOnIMAP(moi, uids[1], shopOrder)

					// Your hour comes: the sweep runs once, with the time
					// the app gives each mailbox.
					moi.timeComesForSnoozes()

					when := fmt.Sprintf("à l'heure prévue, alors que la boîte de %s ne répond plus (%s) et qu'elle a %d mails reportés à réveiller", silentOwner, way.said(), silentOwnerReports)
					// On the server, right after the sweep: back in the
					// inbox, out of "Plus tard", out of your reported mails.
					if inbox := moi.onServer(serverInbox); !containsSubject(inbox, shopOrder.Subject) {
						app.failf("%s, ton mail reporté %q devrait être revenu dans la boîte de réception du serveur IMAP de %s, il n'y est pas (elle contient : %s)", when, shopOrder.Subject, moi.email, quotedList(inbox))
					}
					expectNotInLater(moi, shopOrder, when+", son heure est venue")
					expectNotReported(moi, shopOrder, when+", son heure est venue")

					// On the inbox screen, once it syncs.
					moi.sync()
					moi.expectBackInInbox(shopOrder.Subject, when+", après une synchronisation")
					// The control: the mail nobody reported is still there.
					moi.expectShows(uids[0], bankStatement.Subject)
				})
			},
		},
		{
			phrase: "Les mails reportés de la personne dont la boîte ne répond plus restent prévus : ils reviennent dans sa boîte de réception dès qu'elle répond de nouveau.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.inEachOutage(func(app *testApp, way outage) {
					elle, line := app.imapPersonOnLine(silentOwner)
					uids := elle.receive(silentBoxMails...)
					elle.sync()
					for i, m := range silentBoxMails {
						reportedOnIMAP(elle, uids[i], m)
					}

					// Her provider goes down, in this way, the hour of her
					// reports comes, and the sweep keeps meeting a mailbox
					// that does not answer, hour after hour: more passes
					// than the tries after which a mail that cannot be
					// brought back is given up. Those passes give her
					// mailbox a second, not the app's 30: silent once open,
					// it holds each pass that long, and what they leave is
					// the point, not their length.
					restore := app.sweepGivesEachMailbox(time.Second)
					line.stopsAnswering(way)
					elle.timeComesForSnoozes()
					for i := 0; i < maxSnoozeWakeAttempts; i++ {
						app.timePasses(time.Hour)
						app.h.wakeDueSnoozes()
					}

					// Still scheduled: her "Prévus" tab shows each of them.
					for _, m := range silentBoxMails {
						if _, ok := elle.reportedRow(m.Subject); !ok {
							app.failf("après %d heures sans réponse de sa boîte (%s), les mails reportés de %s devraient montrer encore le mail %q, toujours prévu : ils ne le montrent plus (ils montrent : %s)", maxSnoozeWakeAttempts, way.said(), elle.email, m.Subject, describeReported(elle.reported()))
						}
					}

					// Her provider answers again, and the sweep's next pass
					// comes, a minute later, with the app's own time.
					restore()
					line.answersAgain()
					app.timePasses(time.Minute)
					app.h.wakeDueSnoozes()

					when := fmt.Sprintf("au passage du réveil qui suit le retour de sa boîte, une minute après (elle ne répondait plus : %s)", way.said())
					inbox := elle.onServer(serverInbox)
					for _, m := range silentBoxMails {
						if !containsSubject(inbox, m.Subject) {
							app.failf("%s, le mail reporté %q de %s devrait être revenu dans la boîte de réception de son serveur IMAP, il n'y est pas (elle contient : %s)", when, m.Subject, elle.email, quotedList(inbox))
						}
						expectNotInLater(elle, m, when+", il est revenu dans la boîte de réception")
						expectNotReported(elle, m, when+", il est revenu dans la boîte de réception")
					}

					// On her inbox screen, once it syncs.
					elle.sync()
					for _, m := range silentBoxMails {
						elle.expectBackInInbox(m.Subject, when+", après une synchronisation")
					}
				})
			},
		},
	})
}
