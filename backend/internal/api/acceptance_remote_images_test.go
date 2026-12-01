//go:build acceptance

package api

// The remote images of a mail, and whether the reader is told to show them.
//
// A remote image is an <img> whose src is an http or https address: the
// browser fetches it from the sender's server when the mail is drawn, and
// that fetch tells the sender the mail was opened, when, and from which
// network address. A read receipt nobody agreed to. Nohé decided they are
// hidden by default: "Afficher les images" shows them for one mail, on the
// screen only, and "Toujours pour cet expéditeur" is remembered on the
// account, for that sender's address.
//
// The hiding itself happens in the browser, which no scenario runs. What the
// server owns, and what these helpers look at, is the remembered choice: the
// remoteImagesAllowed the reader receives with a mail (GET /api/emails/{id}),
// next to the HTML it renders, and the route that records or removes the
// choice (PUT /api/senders/images).

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
)

// remoteImageMail is a newsletter from from whose HTML version draws one
// remote image, image (an https address on the sender's side), and whose text
// version says the same thing without it.
func remoteImageMail(from, subject, image string) incoming {
	return incoming{
		From:    from,
		Subject: subject,
		Body:    subject + ". Découvrez nos offres sur notre site.",
		HTML: fmt.Sprintf(`<html><body><h1>%s</h1><img src="%s" width="600" alt="Nos offres"><p>Découvrez nos offres sur notre site.</p></body></html>`,
			html.EscapeString(subject), html.EscapeString(image)),
	}
}

// remoteImageInHTML finds an <img> whose src is an http or https address:
// what makes the screen fetch a picture from the sender's server.
var remoteImageInHTML = regexp.MustCompile(`(?i)<img\b[^>]*\ssrc\s*=\s*["']?\s*https?://`)

// openedForImages is what the reader receives when it opens a mail, as far as
// the images sentences look at it: the HTML it renders, and the server's word
// on the remote images in it. said is false when the answer carries no
// remoteImagesAllowed boolean at all, which a screen reads as nothing said.
type openedForImages struct {
	bodyHTML string
	allowed  bool
	said     bool
	// raw is remoteImagesAllowed as the answer carried it, for a failure.
	raw interface{}
}

// openForImages opens a mail in the reader, the way it loads one (getEmail in
// services/api.js, with markRead), and stops the scenario when it does not
// open.
func (a *testApp) openForImages(id string) openedForImages {
	a.t.Helper()
	code, out := a.call(http.MethodGet, "/api/emails/"+url.PathEscape(id)+"?markRead=1", nil)
	if code != http.StatusOK {
		a.fatalf("le mail %s ne s'ouvre pas dans la liseuse : GET /api/emails/%s a répondu %s", a.describe(id), id, answer{code: code, body: out})
	}
	var got openedForImages
	got.bodyHTML, _ = out["bodyHtml"].(string)
	got.raw = out["remoteImagesAllowed"]
	got.allowed, got.said = got.raw.(bool)
	return got
}

// expectRemoteImagesMasked opens each mail and checks that the reader is told
// to mask its remote images: remoteImagesAllowed is there, and false. The
// mail must reach the reader with its remote image, or there is nothing to
// mask and the scenario proves nothing.
func (a *testApp) expectRemoteImagesMasked(ids ...string) {
	a.t.Helper()
	for _, id := range ids {
		a.expectOneMasked(id)
	}
}

// expectOneMasked is that check on one mail.
func (a *testApp) expectOneMasked(id string) {
	a.t.Helper()
	got := a.openForImages(id)
	if !remoteImageInHTML.MatchString(got.bodyHTML) {
		a.fatalf("le mail %s devrait arriver dans la liseuse avec son image distante, la liseuse reçoit le HTML %q : le scénario ne prouve rien (à corriger dans acceptance_fakegmail_test.go)", a.describe(id), got.bodyHTML)
	}
	switch {
	case !got.said && got.raw == nil:
		a.failf("à l'ouverture du mail %s, ses images distantes devraient être masquées : la réponse du serveur ne dit pas de les masquer (pas de champ remoteImagesAllowed), la liseuse les charge donc depuis le serveur de l'expéditeur", a.describe(id))
	case !got.said:
		a.failf("à l'ouverture du mail %s, ses images distantes devraient être masquées : remoteImagesAllowed devrait valoir false, il vaut %v", a.describe(id), got.raw)
	case got.allowed:
		a.failf("à l'ouverture du mail %s, ses images distantes devraient être masquées, le serveur dit de les afficher (remoteImagesAllowed vaut true)", a.describe(id))
	}
}

// expectRemoteImagesShown opens each mail and checks that the reader is told
// to show its remote images (remoteImagesAllowed is there, and true), and
// that it receives them: the screen can only show the images of the HTML it
// is handed.
func (a *testApp) expectRemoteImagesShown(ids ...string) {
	a.t.Helper()
	for _, id := range ids {
		a.expectOneShown(id)
	}
}

// expectOneShown is that check on one mail.
func (a *testApp) expectOneShown(id string) {
	a.t.Helper()
	got := a.openForImages(id)
	switch {
	case !got.said && got.raw == nil:
		a.failf("à l'ouverture du mail %s, ses images distantes devraient s'afficher : la réponse du serveur ne dit pas de les afficher (pas de champ remoteImagesAllowed)", a.describe(id))
	case !got.said:
		a.failf("à l'ouverture du mail %s, ses images distantes devraient s'afficher : remoteImagesAllowed devrait valoir true, il vaut %v", a.describe(id), got.raw)
	case !got.allowed:
		a.failf("à l'ouverture du mail %s, ses images distantes devraient s'afficher, le serveur dit de les masquer (remoteImagesAllowed vaut false)", a.describe(id))
	}
	if !remoteImageInHTML.MatchString(got.bodyHTML) {
		a.failf("le mail %s devrait s'ouvrir avec son image distante, la liseuse reçoit le HTML %q", a.describe(id), got.bodyHTML)
	}
}

// alwaysShowImagesFrom is "Toujours pour cet expéditeur" in the reader: the
// choice, remembered on the account, to show the remote images of every mail
// from sender, the address of the mail's From.
func (a *testApp) alwaysShowImagesFrom(sender string) {
	a.t.Helper()
	a.chooseImagesFor(sender, true, "« Toujours pour cet expéditeur »")
}

// stopAlwaysShowingImagesFrom takes that choice back: the mails of sender
// are then opened as those of a sender nobody chose anything for.
func (a *testApp) stopAlwaysShowingImagesFrom(sender string) {
	a.t.Helper()
	a.chooseImagesFor(sender, false, "le retrait de « Toujours pour cet expéditeur »")
}

// chooseImagesFor records (allowed) or removes the choice for sender, and
// stops the scenario when the server does not take it: nothing after it
// would then say anything about the choice. what names the click.
func (a *testApp) chooseImagesFor(sender string, allowed bool, what string) {
	a.t.Helper()
	code, out := a.call(http.MethodPut, "/api/senders/images", map[string]interface{}{"sender": sender, "allowed": allowed})
	if code != http.StatusOK {
		a.fatalf("%s pour %s devrait être enregistré sur ton compte, le serveur a répondu %s (PUT /api/senders/images)", what, sender, answer{code: code, body: out})
	}
}
