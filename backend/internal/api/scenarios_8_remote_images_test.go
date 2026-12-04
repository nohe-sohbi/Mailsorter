//go:build acceptance

package api

// The remote images of your mails: the pictures a mail fetches from its
// sender's server when it is opened, which tell the sender it was opened and
// from which address. Hidden unless you chose "Toujours pour cet expéditeur"
// for that sender's address; what the screen does with "Afficher les images"
// for one mail is the screen's alone and no sentence here is about it.
//
// The mails arrive over the Gmail API (the fake Gmail), each with an HTML
// version drawing one remote image (remoteImageMail). The helpers are in
// acceptance_remote_images_test.go.

import "testing"

func TestScenarios_RemoteImages(t *testing.T) {
	playScenarios(t, "Les images de tes mails", []scenario{
		{
			phrase: "Quand tu ouvres un mail d'un expéditeur pour qui tu n'as rien choisi, ses images distantes sont masquées.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				ids := app.receiveAndSync(
					remoteImageMail("Boutique <news@boutique.fr>", "Soldes d'hiver", "https://boutique.fr/images/soldes-hiver.jpg"),
				)
				app.expectRemoteImagesMasked(ids[0])
			},
		},
		{
			// The mail already there is written News@Boutique.fr with a
			// display name, the one received after it with neither, and the
			// choice names news@boutique.fr: one sender, whatever the case of
			// its address and the name shown before it.
			phrase: "Après « Toujours pour cet expéditeur », ses mails s'ouvrent avec leurs images, même un mail reçu après ce choix.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				before := app.receiveAndSync(
					remoteImageMail("Boutique <News@Boutique.fr>", "Soldes d'hiver", "https://boutique.fr/images/soldes-hiver.jpg"),
				)
				app.alwaysShowImagesFrom("news@boutique.fr")
				after := app.receiveAndSync(
					remoteImageMail("news@boutique.fr", "Nouvelle collection", "https://boutique.fr/images/collection.jpg"),
				)
				app.expectRemoteImagesShown(before[0])
				app.expectRemoteImagesShown(after[0])
			},
		},
		{
			// offres@boutique.fr shares the domain AND the display name of
			// the sender you trust: neither makes it that sender.
			phrase: "Ce choix ne vaut que pour cet expéditeur : un mail d'un autre expéditeur, même du même domaine, garde ses images masquées.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				ids := app.receiveAndSync(
					remoteImageMail("Boutique <news@boutique.fr>", "Soldes d'hiver", "https://boutique.fr/images/soldes-hiver.jpg"),
					remoteImageMail("Boutique <offres@boutique.fr>", "Offre réservée", "https://boutique.fr/images/offre.jpg"),
					remoteImageMail("Le Journal <lettre@journal.fr>", "La lettre du matin", "https://journal.fr/images/une.jpg"),
				)
				app.alwaysShowImagesFrom("news@boutique.fr")
				// The choice took effect for the sender it names, or the two
				// mails below would stay masked for no reason the sentence
				// gives.
				app.expectRemoteImagesShown(ids[0])
				app.expectRemoteImagesMasked(ids[1])
				app.expectRemoteImagesMasked(ids[2])
			},
		},
		{
			phrase: "Quand tu retires ce choix, ses mails s'ouvrent de nouveau avec leurs images masquées.",
			status: validated,
			run: func(t *testing.T, app *testApp) {
				ids := app.receiveAndSync(
					remoteImageMail("Boutique <news@boutique.fr>", "Soldes d'hiver", "https://boutique.fr/images/soldes-hiver.jpg"),
					remoteImageMail("Boutique <News@Boutique.fr>", "Nouvelle collection", "https://boutique.fr/images/collection.jpg"),
				)
				app.alwaysShowImagesFrom("news@boutique.fr")
				// They opened with their images, or taking the choice back
				// would change nothing the sentence can see.
				app.expectRemoteImagesShown(ids...)
				app.stopAlwaysShowingImagesFrom("news@boutique.fr")
				app.expectRemoteImagesMasked(ids...)
			},
		},
	})
}
