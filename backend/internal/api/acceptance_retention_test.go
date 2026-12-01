//go:build acceptance

package api

// The harness half of the retention setting (scenarios_10_retention_test.go):
// the duration a person chooses in Réglages, what is already old in their
// account when the housekeeping pass comes, and what that pass leaves of it.
//
// A sentence about an action of 100 days ago cannot wait 100 days, so the old
// things are made by the app itself and only their date is old:
//
//   - an action really happens (act), then its history lines are dated back
//     (historyDatedBack), the one field the sentences are about;
//   - a mail arrives already dated by its server (receivedDaysAgo), and that
//     date is the one the sync keeps as when it was received;
//   - the copy of a mail already out of the inbox is the one the reader keeps
//     when the mail is opened (openMail): the sync only copies the inbox, and
//     the reader copies a mail as Gmail hands it over, wherever it is.
//
// What a person sees of the result is read the way the screens read it: the
// Historique screen (historyScreenAs), Réglages (GET /api/account/settings),
// and the export of their data (GET /api/account/export), which lists every
// copy of a mail Mailsorter keeps for them.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// retentionField is the setting of Réglages the sentences are about: how
// many days Mailsorter keeps the copies of a person's mails and their
// history, 0 for always.
const retentionField = "retentionDays"

// daysAgo is that many days of 24 hours before now.
func daysAgo(days int) time.Time {
	return time.Now().Add(-time.Duration(days) * 24 * time.Hour)
}

// retentionWords is a duration as Réglages names it, in a failure message.
func retentionWords(days int) string {
	switch days {
	case 0:
		return "toujours"
	case 365:
		return "1 an"
	}
	return fmt.Sprintf("%d jours", days)
}

// retentionIn is the duration a settings answer carries, and whether it
// carries one at all.
func retentionIn(settings map[string]interface{}) (int, bool) {
	v, ok := settings[retentionField].(float64)
	if !ok || v != float64(int(v)) {
		return 0, false
	}
	return int(v), true
}

// shownRetention is the duration a settings answer carries, in a failure
// message: "aucune durée" when it carries none.
func shownRetention(settings map[string]interface{}) string {
	if days, ok := retentionIn(settings); ok {
		return "« " + retentionWords(days) + " »"
	}
	if v, there := settings[retentionField]; there {
		return fmt.Sprintf("une durée illisible (%v)", v)
	}
	return "aucune durée"
}

// ---------------------------------------------------------------------------
// Réglages
// ---------------------------------------------------------------------------

// setRetentionAs sends a duration from Réglages, as whoever holds this
// session, and returns the answer whatever it is.
func (a *testApp) setRetentionAs(token string, days int) answer {
	a.t.Helper()
	code, out := a.callAs(token, http.MethodPut, "/api/account/settings", map[string]int{retentionField: days})
	return answer{code: code, body: out}
}

// chooseRetentionAs is choosing a duration in Réglages, as whoever holds this
// session (who names them in a failure). It stops the scenario when the
// server does not take it: a sentence about what happens with a duration
// proves nothing if the duration was never saved. Whether it comes back as
// chosen is a sentence of its own; this only expects the save to go through.
func (a *testApp) chooseRetentionAs(token, who string, days int) {
	a.t.Helper()
	if got := a.setRetentionAs(token, days); got.code != http.StatusOK {
		a.fatalf("la durée de conservation « %s » de %s n'a pas pu être enregistrée : PUT /api/account/settings a répondu %s : le scénario ne prouve rien", retentionWords(days), who, got)
	}
}

// chooseRetention is chooseRetentionAs for the scenario's user.
func (a *testApp) chooseRetention(days int) {
	a.t.Helper()
	a.chooseRetentionAs(a.token, scenarioUser, days)
}

// settingsShownAs is Réglages as it loads (GET /api/account/settings), as
// whoever holds this session.
func (a *testApp) settingsShownAs(token, who string) map[string]interface{} {
	a.t.Helper()
	code, out := a.callAs(token, http.MethodGet, "/api/account/settings", nil)
	if code != http.StatusOK {
		a.fatalf("les réglages de %s ne s'affichent pas : GET /api/account/settings a répondu %d : %v", who, code, out)
	}
	return out
}

// ---------------------------------------------------------------------------
// What is already old when the housekeeping comes
// ---------------------------------------------------------------------------

// historyDatedBack dates every history line of this mail that many days
// back: the action happened for real, only its date is written back, as if it
// had been done then. It stops the scenario when the mail has no line to
// date: there is then nothing for the sentence to look at.
func (a *testApp) historyDatedBack(id string, days int) {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := a.h.db.ActionLog().UpdateMany(ctx,
		bson.M{"userId": scenarioUser, "messageId": id},
		bson.M{"$set": bson.M{"createdAt": daysAgo(days)}})
	if err != nil {
		a.fatalf("report dans le passé de l'historique du mail %s : %v", a.describe(id), err)
	}
	if res.MatchedCount == 0 {
		a.fatalf("l'historique ne montre aucune ligne pour le mail %s, rien à dater d'il y a %d jours : le scénario ne prouve rien", a.describe(id), days)
	}
}

// receivedDaysAgo delivers one mail to the Gmail inbox, unread, received that
// many days ago: its Date header and Gmail's own date both say so, and the
// sync keeps that date. It does not sync.
func (a *testApp) receivedDaysAgo(days int, m incoming) string {
	a.t.Helper()
	return a.deliverDated(days, m, map[string]bool{labelInbox: true, labelUnread: true})
}

// archivedDaysAgo puts one mail in Gmail, received that many days ago and
// archived since: read, out of the inbox. Mailsorter has no copy of it until
// the mail is opened (openMail).
func (a *testApp) archivedDaysAgo(days int, m incoming) string {
	a.t.Helper()
	return a.deliverDated(days, m, map[string]bool{})
}

// deliverDated is the fake Gmail holding a mail dated that many days back,
// with these labels.
func (a *testApp) deliverDated(days int, m incoming, labels map[string]bool) string {
	a.t.Helper()
	if m.Subject == "" {
		a.fatalf("un mail daté d'il y a %d jours a besoin d'un sujet, qui le nomme dans le rapport (à corriger dans le scénario)", days)
	}
	if m.HTML != "" || m.Attachment != nil {
		a.fatalf("le faux Gmail ne sait pas déposer le mail %q avec sa version HTML ou sa pièce jointe : à ajouter dans acceptance_fakegmail_test.go avant d'écrire ce scénario", m.Subject)
	}
	body := m.Body
	if body == "" {
		body = "Bonjour, ceci est le message " + m.Subject + "."
	}
	return a.gmail.add(&fakeMessage{
		from:                m.From,
		to:                  scenarioUser,
		subject:             m.Subject,
		body:                body,
		date:                daysAgo(days),
		listUnsubscribe:     m.Unsubscribe,
		listUnsubscribePost: m.UnsubscribePost,
		labels:              labels,
	})
}

// openMail is opening a mail in the reader (getEmail in services/api.js,
// with markRead), which keeps a copy of it as Gmail hands it over, archived
// or not. It expects the mail to open.
func (a *testApp) openMail(id string) {
	a.t.Helper()
	a.mustCall(http.MethodGet, "/api/emails/"+url.PathEscape(id)+"?markRead=1", nil, http.StatusOK)
}

// receivedDaysAgo delivers one mail to this person's IMAP inbox, unread,
// received that many days ago: their server dates it (INTERNALDATE), and the
// sync keeps that date. It does not sync.
func (p *imapPerson) receivedDaysAgo(days int, m incoming) string {
	p.app.t.Helper()
	if m.Subject == "" {
		p.app.fatalf("un mail daté d'il y a %d jours a besoin d'un sujet, qui le nomme dans le rapport (à corriger dans le scénario)", days)
	}
	return p.deliver(m, 0, daysAgo(days), nil, nil)
}

// ---------------------------------------------------------------------------
// The housekeeping, and what is left after it
// ---------------------------------------------------------------------------

// housekeepingRuns is the housekeeping pass Mailsorter runs in the
// background (runRetentionSweep, retention.go), run once now: what its loop
// does when its time comes. The harness builds the Handler without
// NewHandler, so no loop runs on its own; a scenario calls this at the moment
// it chooses, as timeComesForSnoozes does for the snooze sweep.
func (a *testApp) housekeepingRuns() {
	a.t.Helper()
	a.h.runRetentionSweep()
}

// historyShows reports whether the Historique screen of the scenario's user
// shows a line for this action on this mail.
func (a *testApp) historyShows(id, action string) bool {
	a.t.Helper()
	for _, l := range a.historyScreenAs(a.token, scenarioUser) {
		if l.MessageID == id && l.Action == action {
			return true
		}
	}
	return false
}

// exportedMail is one copy of a mail in the export of a person's data: the
// "emails" list of GET /api/account/export.
type exportedMail struct {
	MessageID    string    `json:"messageId"`
	Subject      string    `json:"subject"`
	ReceivedDate time.Time `json:"receivedDate"`
}

// exportedMailsAs is the copies of mails the export of this person's data
// lists ("Exporter mes données" on the Compte screen), as whoever holds this
// session.
func (a *testApp) exportedMailsAs(token, who string) []exportedMail {
	a.t.Helper()
	code, out := a.callAs(token, http.MethodGet, "/api/account/export", nil)
	if code != http.StatusOK {
		a.fatalf("l'export des données de %s a échoué : GET /api/account/export a répondu %d : %v", who, code, out)
	}
	list, ok := out["emails"]
	if !ok {
		a.fatalf("l'export des données de %s ne contient pas de liste de mails (\"emails\") : %v", who, out)
	}
	raw, err := json.Marshal(list)
	if err != nil {
		a.fatalf("liste de mails illisible dans l'export des données de %s : %v", who, err)
	}
	var mails []exportedMail
	if err := json.Unmarshal(raw, &mails); err != nil {
		a.fatalf("liste de mails illisible dans l'export des données de %s : %v (reçu : %s)", who, err, raw)
	}
	return mails
}

// exportedCopyAs returns the copy of the mail with this id in the export of
// this person's data, and whether the export holds one.
func (a *testApp) exportedCopyAs(token, who, id string) (exportedMail, bool) {
	a.t.Helper()
	for _, m := range a.exportedMailsAs(token, who) {
		if m.MessageID == id {
			return m, true
		}
	}
	return exportedMail{}, false
}

// requireOldCopyAs stops the scenario unless the export of this person's data
// holds a copy of the mail with this id, received more than olderThan days
// ago: a sentence about what the housekeeping does to an old copy proves
// nothing about a copy that is not there, or not old.
func (a *testApp) requireOldCopyAs(token, who, id, subject string, olderThan int) {
	a.t.Helper()
	copied, ok := a.exportedCopyAs(token, who, id)
	if !ok {
		a.fatalf("avant le ménage, l'export des données de %s devrait contenir la copie du mail %q, il ne la contient pas : le scénario ne prouve rien", who, subject)
	}
	if !copied.ReceivedDate.Before(daysAgo(olderThan)) {
		a.fatalf("avant le ménage, la copie du mail %q de %s devrait dire qu'il a été reçu il y a plus de %d jours, elle dit le %s : le scénario ne prouve rien", subject, who, olderThan, copied.ReceivedDate.Format("02/01/2006"))
	}
}
