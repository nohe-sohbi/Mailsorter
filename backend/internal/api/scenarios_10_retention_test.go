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

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// twoYears is the "deux ans" of the first sentence, in days.
const twoYears = 730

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
			},
		},
		{
			phrase: "Avec une conservation de 90 jours, un mail encore dans ta boîte de réception reste après le ménage, même reçu il y a un an.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				subject := "Contrat d'il y a un an"

				// On Gmail, where the copy says the mail is in the inbox by
				// its labels.
				id := app.receivedDaysAgo(365, incoming{From: "Assurance <contact@assurance.fr>", Subject: subject})
				app.sync()
				app.requireOldCopyAs(app.token, scenarioUser, id, subject, 90)
				app.chooseRetention(90)

				// On a mailbox reached over IMAP, where a copy carries no
				// label (its folder says where the mail is), and where the
				// copy is what the inbox screen lists.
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
	})
}
