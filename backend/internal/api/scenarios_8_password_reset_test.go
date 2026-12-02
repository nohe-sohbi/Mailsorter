//go:build acceptance

package api

// A forgotten password.
//
// Someone who created their account with an address and a password, and no
// longer knows the password, asks for a link by mail from the landing page,
// and chooses a new password with it. The mail leaves from the instance's own
// sending server, since the person asking is not signed in; each scenario
// runs one (acceptance_password_reset_test.go) and reads the link from the
// mail that reached it, as the person would. The sign-ins that check which
// password works come from another address than the one the person asks
// from: they are the proof, not the person's steps, and must not spend the
// person's attempts at the throttle.

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

// The person of these sentences, and the passwords they go through.
const (
	forgetfulEmail  = "camille@exemple.fr"
	forgottenPass   = "l-ancien-mot-de-passe"
	chosenPass      = "le-nouveau-mot-de-passe"
	secondChoice    = "un-troisieme-mot-de-passe"
	unknownResetFor = "personne@exemple.fr"
)

// resetLinkLife is the 30 minutes of the sentence, written out rather than
// read from the code: a change to it must show here as a KO.
const resetLinkLife = 30 * time.Minute

func TestScenarios_PasswordReset(t *testing.T) {
	playScenarios(t, "Mot de passe oublié", []scenario{
		{
			phrase: "Quand tu demandes un nouveau mot de passe pour ton compte, tu reçois un mail avec un lien pour le changer.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				outbox := app.instanceSendsMail()
				app.accountWithPassword(forgetfulEmail, forgottenPass)

				camille := app.visitorFrom("203.0.113.20")
				camille.expectResetOffered(true)
				camille.expectRequestTaken(forgetfulEmail, camille.forgotPassword(forgetfulEmail))

				outbox.waitForMailsTo(forgetfulEmail, 1)
				sent := outbox.mails()
				if len(sent) != 1 {
					app.failf("le serveur d'envoi de l'instance devrait avoir reçu un mail, un seul, pour %s, il a reçu : %s", forgetfulEmail, describeInstanceMails(sent))
				}
				if len(sent) == 0 {
					return
				}
				m := sent[0]
				if !onlyAddress(m.envelopeTo, forgetfulEmail) || !onlyAddress(m.to, forgetfulEmail) {
					app.failf("le mail du nouveau mot de passe devrait être adressé à %s, et à lui seul, il est adressé à %v (enveloppe : %v)", forgetfulEmail, m.to, m.envelopeTo)
				}
				if !onlyAddress(m.from, resetFrom) {
					app.failf("le mail du nouveau mot de passe devrait partir de l'adresse d'envoi de l'instance, %s, il part de %v", resetFrom, m.from)
				}
				outbox.linkIn(m)
			},
		},
		{
			phrase: "Ce lien te permet de choisir un nouveau mot de passe, avec lequel tu te connectes ensuite, et l'ancien ne marche plus.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				outbox := app.instanceSendsMail()
				app.accountWithPassword(forgetfulEmail, forgottenPass)

				camille := app.visitorFrom("203.0.113.20")
				token := camille.receiveResetLink(outbox, forgetfulEmail)
				camille.expectPasswordChanged("le lien reçu par "+forgetfulEmail, camille.choosePassword(token, chosenPass))

				check := app.visitorFrom("198.51.100.4")
				check.expectLetIn("Camille, avec le mot de passe choisi par le lien,", forgetfulEmail,
					check.signIn(forgetfulEmail, chosenPass), http.StatusOK)
				check.expectWrongPassword("« Se connecter » de "+forgetfulEmail+" avec son ancien mot de passe",
					check.signIn(forgetfulEmail, forgottenPass))
			},
		},
		{
			phrase: "Le même lien ne sert qu'une fois.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				outbox := app.instanceSendsMail()
				app.accountWithPassword(forgetfulEmail, forgottenPass)

				camille := app.visitorFrom("203.0.113.20")
				token := camille.receiveResetLink(outbox, forgetfulEmail)
				camille.expectPasswordChanged("le lien reçu par "+forgetfulEmail+", suivi une première fois,", camille.choosePassword(token, chosenPass))
				camille.expectLinkRefused("le même lien, suivi une deuxième fois pour choisir un autre mot de passe,", camille.choosePassword(token, secondChoice))

				check := app.visitorFrom("198.51.100.4")
				check.expectWrongPassword("« Se connecter » de "+forgetfulEmail+" avec le mot de passe choisi la deuxième fois",
					check.signIn(forgetfulEmail, secondChoice))
				check.expectLetIn("Camille, avec le mot de passe choisi la première fois,", forgetfulEmail,
					check.signIn(forgetfulEmail, chosenPass), http.StatusOK)
			},
		},
		{
			phrase: "Un lien demandé il y a plus de 30 minutes est refusé.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				outbox := app.instanceSendsMail()
				app.accountWithPassword(forgetfulEmail, forgottenPass)
				camille := app.visitorFrom("203.0.113.20")
				check := app.visitorFrom("198.51.100.4")

				// Asked 31 minutes ago: refused, and the password is the
				// one it was.
				late := camille.receiveResetLink(outbox, forgetfulEmail)
				app.timePassesForResetLinks(forgetfulEmail, resetLinkLife+time.Minute)
				camille.expectLinkRefused("le lien demandé il y a 31 minutes par "+forgetfulEmail, camille.choosePassword(late, secondChoice))
				check.expectWrongPassword("« Se connecter » de "+forgetfulEmail+" avec le mot de passe choisi par un lien de 31 minutes",
					check.signIn(forgetfulEmail, secondChoice))
				check.expectLetIn("Camille, avec son mot de passe d'avant le lien de 31 minutes,", forgetfulEmail,
					check.signIn(forgetfulEmail, forgottenPass), http.StatusOK)

				// Asked 29 minutes ago: still good, so the limit is the
				// sentence's 30 minutes and not less.
				inTime := camille.receiveResetLink(outbox, forgetfulEmail)
				app.timePassesForResetLinks(forgetfulEmail, resetLinkLife-time.Minute)
				camille.expectPasswordChanged("le lien demandé il y a 29 minutes par "+forgetfulEmail, camille.choosePassword(inTime, chosenPass))
				check.expectLetIn("Camille, avec le mot de passe choisi par un lien de 29 minutes,", forgetfulEmail,
					check.signIn(forgetfulEmail, chosenPass), http.StatusOK)
			},
		},
		{
			phrase: "Quand l'adresse n'a pas de compte, la demande reçoit exactement la même réponse, et aucun mail ne part.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				outbox := app.instanceSendsMail()
				app.accountWithPassword(forgetfulEmail, forgottenPass)

				someone := app.visitorFrom("203.0.113.20")
				forNobody := someone.forgotPassword(unknownResetFor)
				forCamille := someone.forgotPassword(forgetfulEmail)
				// Compared with a request the server took: two refusals
				// alike would prove nothing.
				someone.expectRequestTaken(forgetfulEmail, forCamille)
				if forNobody.code != forCamille.code || !bytes.Equal(forNobody.body, forCamille.body) {
					app.failf("la demande pour %s, qui n'a pas de compte, devrait recevoir exactement la même réponse que celle pour %s, qui en a un : elle reçoit %s, l'autre %s", unknownResetFor, forgetfulEmail, forNobody, forCamille)
				}

				// The server does send in this scenario: Camille's mail
				// arrives. Then a bounded wait for any other.
				outbox.waitForMailsTo(forgetfulEmail, 1)
				time.Sleep(resetNoMailWait)
				sent := outbox.mails()
				if toNobody := mailsTo(sent, unknownResetFor); len(toNobody) > 0 {
					app.failf("aucun mail ne devrait partir pour %s, qui n'a pas de compte, le serveur d'envoi de l'instance en a reçu : %s", unknownResetFor, describeInstanceMails(toNobody))
				}
				if len(sent) != 1 {
					app.failf("le serveur d'envoi de l'instance devrait avoir reçu un seul mail, celui de %s, il a reçu : %s", forgetfulEmail, describeInstanceMails(sent))
				}
			},
		},
		{
			phrase: "Après le changement de mot de passe, une session ouverte avant sur ce compte ne donne plus accès.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				outbox := app.instanceSendsMail()
				app.accountWithPassword(forgetfulEmail, forgottenPass)

				otherDevice := app.visitorFrom("198.51.100.4")
				before := otherDevice.signedInSession(forgetfulEmail, forgottenPass)

				camille := app.visitorFrom("203.0.113.20")
				token := camille.receiveResetLink(outbox, forgetfulEmail)
				camille.expectPasswordChanged("le lien reçu par "+forgetfulEmail, camille.choosePassword(token, chosenPass))

				if got := otherDevice.bearing(before).call(http.MethodGet, "/api/account/profile", nil); got.code != http.StatusUnauthorized {
					app.failf("la session ouverte sur le compte %s avant le changement de mot de passe ne devrait plus ouvrir l'écran Compte (401), le serveur a répondu %s", forgetfulEmail, got)
				}
			},
		},
		{
			phrase: "Quand l'instance n'a pas de serveur d'envoi, la réinitialisation n'est pas proposée et une demande est refusée.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				app.instanceWithoutSendingServer()
				app.accountWithPassword(forgetfulEmail, forgottenPass)

				camille := app.visitorFrom("203.0.113.20")
				camille.expectResetOffered(false)
				got := camille.forgotPassword(forgetfulEmail).answer()
				if got.code != http.StatusServiceUnavailable || got.said() == "" {
					app.failf("sur une instance sans serveur d'envoi, la demande d'un nouveau mot de passe pour %s devrait être refusée, 503 avec un message, le serveur a répondu %s", forgetfulEmail, got)
				}
			},
		},
	})
}
