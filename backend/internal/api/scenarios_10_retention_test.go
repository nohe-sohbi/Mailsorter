//go:build acceptance

package api

// How long Mailsorter keeps the copies of your mails and your history.
//
// The rule Nohé validated: each person chooses, in Réglages, how long
// Mailsorter keeps what it holds of them: 30 days, 90 days, 1 year, or
// always. Always is the default: nothing is erased unless the person chose
// it. What a duration erases, the housekeeping pass erases it, older than
// that many days: the lines of the history (by the date of the action) and
// the copies of the mails that are no longer in the inbox (by the date the
// mail was received). A mail still in the inbox keeps its copy, however old.
//
// The housekeeping is a background pass; the scenarios run it once, at the
// moment they choose (housekeepingRuns). The old things are made by the app
// itself, only their date is old (see acceptance_retention_test.go): the
// copy of an archived mail is the one the reader keeps when the mail is
// opened, since the sync only copies what is in the inbox.
//
// The first sentence and the fourth hold before any of this exists: they are
// the guards of what the setting must never erase.
//
// The seventh to the tenth came from a review of the first implementation,
// on Gmail: a mail still in the inbox whose copy the sync no longer rewrites
// (opened in the reader, or below the hundred newest mails a sync reads), a
// copy archived from Mailsorter that still says the inbox, and the AI's
// proposals, erased once answered, never while they wait for an answer.
//
// A second review found, on Gmail, that what a stored copy says of where the
// mail is can be wrong both ways: a mail archived from Mailsorter then put
// back in the inbox from Gmail itself, and one archived from Gmail itself.
// Only Gmail knows which mails are in the inbox now. The third, the fourth
// and the eighth sentences are played in several cases (inEachCase), each one
// line of the report, OK only when every case holds: the third for a mail
// archived from Gmail itself, the eighth for a mail put back from Gmail
// itself, the fourth for one put back when Gmail cannot list the inbox at
// the moment of the housekeeping.

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// twoYears is the "deux ans" of the first sentence, in days.
const twoYears = 730

// moreThanAHundred is the "plus de 100 mails plus récents" of the eighth
// sentence: the fewest newer mails that make more than a hundred.
const moreThanAHundred = 101

// newerLetters is the "plus de 100 mails plus récents" of the eighth
// sentence: moreThanAHundred letters of a newspaper, to deliver after the old
// mail.
func newerLetters() []incoming {
	newer := make([]incoming, 0, moreThanAHundred)
	for i := 1; i <= moreThanAHundred; i++ {
		newer = append(newer, incoming{From: "Journal <lettre@journal.fr>", Subject: fmt.Sprintf("Lettre n°%d", i)})
	}
	return newer
}

func TestScenarios_Retention(t *testing.T) {
	playScenarios(t, "Ce que Mailsorter garde, et combien de temps", []scenario{
		{
			phrase: "Par défaut, rien n'est effacé : après le ménage, une action d'il y a deux ans est toujours dans ton historique.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				id := app.receivedDaysAgo(twoYears, incoming{From: "Boutique <info@boutique.com>", Subject: "Soldes d'il y a deux ans"})
				app.sync()
				app.act(id, "archive")
				app.historyDatedBack(id, twoYears)
				if !app.historyShows(id, "archive") {
					app.fatalf("avant le ménage, l'historique devrait montrer l'archivage du mail %s fait il y a deux ans, il ne le montre pas : le scénario ne prouve rien", app.describe(id))
				}
				// Nothing erased is the copy of an archived mail as old, too:
				// the one thing besides the history a duration would erase.
				archived := app.archivedDaysAgo(twoYears, incoming{From: "Banque <info@banque.fr>", Subject: "Relevé d'il y a deux ans"})
				app.openMail(archived)
				app.requireOldCopyAs(app.token, scenarioUser, archived, "Relevé d'il y a deux ans", twoYears-1)

				app.housekeepingRuns()

				if !app.historyShows(id, "archive") {
					app.failf("sans durée de conservation choisie, l'archivage du mail %s fait il y a deux ans devrait être toujours dans ton historique après le ménage, il n'y est plus", app.describe(id))
				}
				if _, ok := app.exportedCopyAs(app.token, scenarioUser, archived); !ok {
					app.failf("sans durée de conservation choisie, la copie du mail archivé %s reçu il y a deux ans devrait être toujours là après le ménage, l'export de tes données ne la contient plus", app.describe(archived))
				}
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, après le ménage, une action d'il y a 100 jours a quitté ton historique, et une action d'il y a 10 jours y est toujours.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				old := app.receivedDaysAgo(100, incoming{From: "Boutique <info@boutique.com>", Subject: "Soldes d'il y a 100 jours"})
				recent := app.receivedDaysAgo(10, incoming{From: "Boutique <info@boutique.com>", Subject: "Soldes d'il y a 10 jours"})
				app.sync()
				app.act(old, "archive")
				app.act(recent, "archive")
				app.historyDatedBack(old, 100)
				app.historyDatedBack(recent, 10)
				for _, id := range []string{old, recent} {
					if !app.historyShows(id, "archive") {
						app.fatalf("avant le ménage, l'historique devrait montrer l'archivage du mail %s, il ne le montre pas : le scénario ne prouve rien", app.describe(id))
					}
				}
				app.chooseRetention(90)

				app.housekeepingRuns()

				if app.historyShows(old, "archive") {
					app.failf("avec une conservation de 90 jours, l'archivage du mail %s fait il y a 100 jours devrait avoir quitté ton historique après le ménage, il y est encore", app.describe(old))
				}
				if !app.historyShows(recent, "archive") {
					app.failf("avec une conservation de 90 jours, l'archivage du mail %s fait il y a 10 jours devrait être toujours dans ton historique après le ménage, il n'y est plus", app.describe(recent))
				}
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, la copie d'un mail archivé reçu il y a 100 jours est effacée au ménage : l'export de tes données ne la contient plus.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.inEachCase(
					retentionCase{"archivé avant d'être copié, puis ouvert dans Mailsorter", func(app *testApp) {
						subject := "Facture d'il y a 100 jours"
						id := app.archivedDaysAgo(100, incoming{From: "Boutique <info@boutique.com>", Subject: subject})
						app.openMail(id)
						app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
						app.chooseRetention(90)

						app.housekeepingRuns()

						if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); ok {
							app.failf("avec une conservation de 90 jours, la copie du mail archivé %s reçu il y a 100 jours devrait être effacée au ménage, l'export de tes données la contient encore", app.describe(id))
						}
						// The copy, not the mail: in Gmail it stays where it was.
						app.expectNotInTrash(id)
					}},
					retentionCase{"copié dans la boîte de réception, puis archivé depuis Gmail lui-même", func(app *testApp) {
						subject := "Abonnement d'il y a 100 jours"
						id := app.receivedDaysAgo(100, incoming{From: "Boutique <info@boutique.com>", Subject: subject})
						app.sync()
						// Archived in Gmail itself, not through Mailsorter,
						// then synced: the sync reads the inbox, where the
						// mail no longer is.
						app.archivedInGmailItself(id)
						app.sync()
						app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
						app.chooseRetention(90)

						app.housekeepingRuns()

						if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); ok {
							app.failf("avec une conservation de 90 jours, la copie du mail %s reçu il y a 100 jours, copié quand il était dans ta boîte de réception puis archivé depuis Gmail lui-même, devrait être effacée au ménage, l'export de tes données la contient encore", app.describe(id))
						}
						// The copy, not the mail: in Gmail it stays where it was.
						app.expectNotInTrash(id)
					}},
				)
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, un mail encore dans ta boîte de réception reste après le ménage, même reçu il y a un an.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.inEachCase(
					retentionCase{"sur Gmail et sur une boîte IMAP", func(app *testApp) {
						subject := "Contrat d'il y a un an"

						// On Gmail, a mail the sync copied from the inbox,
						// where it still is.
						id := app.receivedDaysAgo(365, incoming{From: "Assurance <contact@assurance.fr>", Subject: subject})
						app.sync()
						app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
						app.chooseRetention(90)

						// On a mailbox reached over IMAP, where a copy carries
						// no label (its folder says where the mail is), and
						// where the copy is what the inbox screen lists.
						moi := app.imapPerson("boite-imap@exemple.fr")
						uid := moi.receivedDaysAgo(365, incoming{From: "Assurance <contact@assurance.fr>", Subject: subject})
						moi.sync()
						if _, ok := moi.shownRow(uid); !ok {
							app.fatalf("avant le ménage, la boîte de réception de %s devrait montrer son mail n°%s %q, elle ne le montre pas : le scénario ne prouve rien", moi.email, uid, subject)
						}
						app.requireOldCopyAs(moi.token, moi.email, uid, subject, 90)
						app.chooseRetentionAs(moi.token, moi.email, 90)

						app.housekeepingRuns()

						if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); !ok {
							app.failf("avec une conservation de 90 jours, la copie du mail %s, encore dans ta boîte de réception Gmail et reçu il y a un an, devrait rester après le ménage, l'export de tes données ne la contient plus", app.describe(id))
						}
						app.expectInInbox(id)
						if _, ok := app.exportedCopyAs(moi.token, moi.email, uid); !ok {
							app.failf("avec une conservation de 90 jours, la copie du mail n°%s %q de %s, encore dans sa boîte de réception IMAP et reçu il y a un an, devrait rester après le ménage, l'export de ses données ne la contient plus", uid, subject, moi.email)
						}
						moi.expectShows(uid, subject)
					}},
					retentionCase{"Gmail ne peut pas lister ta boîte de réception au moment du ménage", func(app *testApp) {
						subject := "Mutuelle d'il y a un an"
						id := app.receivedDaysAgo(365, incoming{From: "Mutuelle <contact@mutuelle.fr>", Subject: subject})
						app.sync()
						// Archived from Mailsorter, then put back in the
						// inbox from Gmail itself, with no sync since:
						// Mailsorter saw the mail leave, not come back. Only
						// Gmail knows it is in the inbox, and it cannot say.
						app.act(id, "archive")
						app.putBackInInboxInGmailItself(id)
						app.requireInInbox(id)
						app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
						app.chooseRetention(90)
						app.gmailCannotListInbox()

						app.housekeepingRuns()

						if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); !ok {
							app.failf("avec une conservation de 90 jours, la copie du mail %s, encore dans ta boîte de réception et reçu il y a un an, devrait rester après un ménage où Gmail n'a pas pu lister ta boîte de réception (%d demandes de liste refusées par Gmail), l'export de tes données ne la contient plus", app.describe(id), app.gmail.failedListings())
						}
						app.expectInInbox(id)
					}},
				)
			},
		},
		{
			phrase: "La durée de conservation que tu choisis revient telle quelle dans Réglages.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				// Every duration Réglages offers. "Toujours" last: chosen
				// after another one, it must replace it, not read as a
				// setting left out of the request.
				for _, days := range []int{30, 90, 365, 0} {
					got := app.setRetentionAs(app.token, days)
					if got.code != http.StatusOK {
						app.failf("la durée de conservation « %s » choisie dans Réglages devrait être enregistrée, le serveur a répondu %s", retentionWords(days), got)
						continue
					}
					shown := app.settingsShownAs(app.token, scenarioUser)
					savedDays, saved := retentionIn(got.body)
					shownDays, reloaded := retentionIn(shown)
					if !saved || savedDays != days || !reloaded || shownDays != days {
						app.failf("après avoir choisi la durée de conservation « %s », Réglages devrait montrer « %s » : la réponse à l'enregistrement montre %s, Réglages rechargé montre %s", retentionWords(days), retentionWords(days), shownRetention(got.body), shownRetention(shown))
					}
				}
			},
		},
		{
			phrase: "Une durée de conservation autre que 30 jours, 90 jours, 1 an ou toujours est refusée.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.chooseRetention(90)
				before := app.settingsShownAs(app.token, scenarioUser)

				var accepted []string
				for _, days := range []int{1, 7, 14, 29, 31, 45, 60, 89, 91, 180, 364, 366, 730, -1, -90} {
					if got := app.setRetentionAs(app.token, days); got.code != http.StatusBadRequest {
						accepted = append(accepted, fmt.Sprintf("%d (réponse %d)", days, got.code))
					}
				}
				if len(accepted) > 0 {
					app.failf("une durée de conservation autre que 30 jours, 90 jours, 1 an ou toujours devrait être refusée (400), le serveur ne l'a pas refusée pour ces nombres de jours : %s", strings.Join(accepted, ", "))
				}

				// Refused is the whole request: a setting sent along with the
				// duration does not change either.
				digest, _ := before["digestEnabled"].(bool)
				code, out := app.call(http.MethodPut, "/api/account/settings", map[string]interface{}{retentionField: 45, "digestEnabled": !digest})
				if code != http.StatusBadRequest {
					app.failf("une durée de conservation de 45 jours envoyée avec un autre réglage devrait être refusée (400), le serveur a répondu %s", answer{code: code, body: out})
				}

				if after := app.settingsShownAs(app.token, scenarioUser); !reflect.DeepEqual(before, after) {
					app.failf("une durée de conservation refusée ne devrait rien changer dans Réglages : avant %v, après %v", before, after)
				}
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, un mail encore dans ta boîte de réception reste après le ménage, même reçu il y a un an et ouvert dans Mailsorter.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				subject := "Bail d'il y a un an"
				id := app.receivedDaysAgo(365, incoming{From: "Agence <contact@agence.fr>", Subject: subject})
				app.sync()
				// Opened in the reader, which writes its own copy of the mail
				// over the one the sync wrote.
				app.openMail(id)
				app.requireInInbox(id)
				app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
				app.chooseRetention(90)

				app.housekeepingRuns()

				if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); !ok {
					app.failf("avec une conservation de 90 jours, la copie du mail %s, encore dans ta boîte de réception, reçu il y a un an et ouvert dans Mailsorter, devrait rester après le ménage, l'export de tes données ne la contient plus", app.describe(id))
				}
				app.expectInInbox(id)
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, un mail encore dans ta boîte de réception reste après le ménage, même reçu il y a un an et suivi de plus de 100 mails plus récents.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.inEachCase(
					retentionCase{"copié à son arrivée, il y a un an", func(app *testApp) {
						subject := "Garantie d'il y a un an"
						id := app.receivedDaysAgo(365, incoming{From: "Magasin <sav@magasin.fr>", Subject: subject})
						app.sync()
						// That sync ran when the mail arrived, a year ago.
						app.copyLastSyncedDaysAgo(id, 365)
						app.receive(newerLetters()...)
						app.sync()
						app.requireInInbox(id)
						app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
						app.chooseRetention(90)

						app.housekeepingRuns()

						if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); !ok {
							app.failf("avec une conservation de 90 jours, la copie du mail %s, encore dans ta boîte de réception, reçu il y a un an et suivi de %d mails plus récents, devrait rester après le ménage, l'export de tes données ne la contient plus", app.describe(id), moreThanAHundred)
						}
						app.expectInInbox(id)
					}},
					retentionCase{"archivé depuis Mailsorter, puis remis dans la boîte de réception depuis Gmail lui-même", func(app *testApp) {
						subject := "Devis d'il y a un an"
						id := app.receivedDaysAgo(365, incoming{From: "Artisan <devis@artisan.fr>", Subject: subject})
						app.sync()
						// Mailsorter saw the mail leave, not come back; the
						// sync after it reads only the hundred newest mails
						// of the inbox, all newer than this one.
						app.act(id, "archive")
						app.putBackInInboxInGmailItself(id)
						app.receive(newerLetters()...)
						app.sync()
						app.requireInInbox(id)
						app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
						app.chooseRetention(90)

						app.housekeepingRuns()

						if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); !ok {
							app.failf("avec une conservation de 90 jours, la copie du mail %s, archivé depuis Mailsorter puis remis dans ta boîte de réception depuis Gmail lui-même, reçu il y a un an et suivi de %d mails plus récents, devrait rester après le ménage, l'export de tes données ne la contient plus", app.describe(id), moreThanAHundred)
						}
						app.expectInInbox(id)
					}},
				)
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, la copie d'un mail reçu il y a 100 jours et archivé depuis Mailsorter est effacée au ménage : l'export de tes données ne la contient plus.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				subject := "Commande d'il y a 100 jours"
				id := app.receivedDaysAgo(100, incoming{From: "Boutique <info@boutique.com>", Subject: subject})
				app.sync()
				app.act(id, "archive")
				if app.gmail.inInbox(id) {
					app.fatalf("avant le ménage, le mail %s devrait être archivé, il est encore dans ta boîte de réception : le scénario ne prouve rien", app.describe(id))
				}
				app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
				app.chooseRetention(90)

				app.housekeepingRuns()

				if _, ok := app.exportedCopyAs(app.token, scenarioUser, id); ok {
					app.failf("avec une conservation de 90 jours, la copie du mail %s reçu il y a 100 jours et archivé depuis Mailsorter devrait être effacée au ménage, l'export de tes données la contient encore", app.describe(id))
				}
				// The copy, not the mail: in Gmail it stays where it was.
				app.expectNotInTrash(id)
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, une proposition de l'IA déjà traitée il y a 100 jours est effacée au ménage, mais une proposition encore à traiter reste, même vieille de 100 jours.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.ai.willSay("archive", 0.95)
				applied := app.receivedDaysAgo(100, incoming{From: "Boutique <info@boutique.com>", Subject: "Soldes d'il y a 100 jours"})
				ignored := app.receivedDaysAgo(100, incoming{From: "Voyages <promo@voyages.fr>", Subject: "Offre d'il y a 100 jours"})
				pending := app.receivedDaysAgo(100, incoming{From: "Journal <lettre@journal.fr>", Subject: "Lettre d'il y a 100 jours"})
				app.sync()
				app.analyze(applied, ignored, pending)
				// Answered both ways the triage plan offers: "Appliquer" and
				// "Ignorer".
				app.applySuggestion(applied)
				app.ignoreSuggestion(ignored)
				answered := []struct{ id, status string }{{applied, "applied"}, {ignored, "rejected"}}
				for _, p := range answered {
					app.proposalDatedBack(p.id, 100)
					app.requireOldProposal(p.id, p.status, 90)
				}
				app.proposalDatedBack(pending, 100)
				app.requireOldProposal(pending, "pending", 90)
				if !app.planShows(pending) {
					app.fatalf("avant le ménage, le plan de l'IA devrait montrer la proposition encore à traiter pour le mail %s, il ne la montre pas : le scénario ne prouve rien", app.describe(pending))
				}
				app.chooseRetention(90)

				app.housekeepingRuns()

				for _, p := range answered {
					if _, ok := app.exportedProposalFor(p.id); ok {
						app.failf("avec une conservation de 90 jours, la proposition de l'IA %s il y a 100 jours pour le mail %s devrait être effacée au ménage, l'export de tes données la contient encore", proposalWords(p.status), app.describe(p.id))
					}
				}
				if !app.planShows(pending) {
					where := "l'export de tes données ne la contient plus non plus"
					if p, ok := app.exportedProposalFor(pending); ok {
						where = "l'export de tes données la contient encore, " + proposalWords(p.Status)
					}
					app.failf("avec une conservation de 90 jours, la proposition de l'IA encore à traiter pour le mail %s, vieille de 100 jours, devrait rester après le ménage, le plan de l'IA ne la montre plus (%s)", app.describe(pending), where)
				}
			},
		},
	})
}
