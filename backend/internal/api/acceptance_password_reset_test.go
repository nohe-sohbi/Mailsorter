//go:build acceptance

package api

// "Mot de passe oublié": the instance's own sending server, and what the
// person does with the link it sends.
//
// A password reset is the one mail Mailsorter sends to someone who is not
// signed in, so it cannot leave from a user's mailbox: it leaves from a
// sending server of the operator's (resetMail on the Handler, nil when the
// instance has none), and its link points at the app's public address
// (AppBaseURL). The harness runs that server with the fake SMTP server of
// acceptance_smtp_test.go, over implicit TLS on 127.0.0.1 with the test
// certificate the process trusts, and reads the link out of the mail that
// reached it, decoded the way a mail program decodes it. A sentence about the
// link is then about what the person received, never about what a handler
// says it stored.
//
// Sending may happen after the answer, so a mail is waited for with a bounded
// poll, and "no mail" is checked after a bounded wait. The one thing moved by
// hand is the clock: a link older than 30 minutes is aged in the database
// (password_resets, createdAt and expiresAt), never waited for.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// The instance as the operator configured it for these sentences: where the
// app is reached, and the sending server it sends the link from.
const (
	resetAppBaseURL   = "https://mailsorter.example.test"
	resetSMTPUser     = "envoi@mailsorter.example.test"
	resetSMTPPassword = "le-mot-de-passe-du-serveur-d-envoi"
	resetFrom         = "ne-pas-repondre@mailsorter.example.test"
)

// The link of the mail: <AppBaseURL>/reinitialiser?jeton=<token>, the page
// that reads the token and asks for the new password.
const (
	resetLinkPath  = "/reinitialiser"
	resetLinkParam = "jeton"
)

// passwordResetsCollection is where a request for a link is stored: userId
// (the address), tokenHash, expiresAt (createdAt + 30 minutes), usedAt,
// createdAt. Named here rather than read from an accessor so the scenarios
// compile before the code that writes it.
const passwordResetsCollection = "password_resets"

// How long a scenario waits for the mail that brings a link, and, for a
// sentence that says no mail leaves, how long it waits before saying none
// did. Both are bounds, not delays: a mail that arrives sooner ends the first.
const (
	resetMailWait   = 10 * time.Second
	resetNoMailWait = 2 * time.Second
)

// ---------------------------------------------------------------------------
// The instance and its sending server
// ---------------------------------------------------------------------------

// instanceOutbox is the instance's own sending server, as the scenario reads
// it: every mail it took.
type instanceOutbox struct {
	app    *testApp
	server *fakeSMTP
	// reported is how many unsimulated commands are already failures, so a
	// scenario that reads the server twice does not report them twice.
	reported int
}

// instanceSendsMail is an instance whose operator gave it a sending server
// (SMTP_* in production): resetMail points at a fake one that accepts the
// operator's login and password, and the app's public address is set, which
// the link is built on.
func (a *testApp) instanceSendsMail() *instanceOutbox {
	a.t.Helper()
	s := startFakeSMTP(a, resetSMTPUser, resetSMTPPassword)
	a.h.billing.AppBaseURL = resetAppBaseURL
	a.h.resetMail = &ResetMailConfig{
		Endpoint: provider.Endpoint{Host: "127.0.0.1", Port: s.port, TLS: provider.TLSImplicit},
		Username: resetSMTPUser,
		Password: resetSMTPPassword,
		From:     resetFrom,
	}
	return &instanceOutbox{app: a, server: s}
}

// instanceWithoutSendingServer is an instance whose operator gave it none:
// resetMail nil. The app's public address is set all the same, so the
// sending server is the only thing missing.
func (a *testApp) instanceWithoutSendingServer() {
	a.t.Helper()
	a.h.billing.AppBaseURL = resetAppBaseURL
	a.h.resetMail = nil
}

// instanceMail is one mail the instance's sending server took, as its
// recipient's mail program reads it: the addresses, the subject, and the
// text of every text part, decoded from its transfer encoding.
type instanceMail struct {
	sentMail
	text string
}

// mails is every mail the instance's sending server took, oldest first. It
// fails the scenario on any command the server could not simulate, and on a
// mail it cannot read.
func (o *instanceOutbox) mails() []instanceMail {
	a := o.app
	a.t.Helper()
	s := o.server
	s.mu.Lock()
	unsupported := append([]string(nil), s.unsupported...)
	received := append([]smtpMessage(nil), s.received...)
	s.mu.Unlock()

	for _, cmd := range unsupported[o.reported:] {
		a.failf("le faux serveur d'envoi de l'instance a reçu une commande qu'il ne sait pas simuler : %q (à ajouter dans acceptance_smtp_test.go)", cmd)
	}
	o.reported = len(unsupported)

	out := make([]instanceMail, 0, len(received))
	for i, m := range received {
		msg, err := mail.ReadMessage(bytes.NewReader(m.data))
		if err != nil {
			a.failf("le mail n°%d reçu par le serveur d'envoi de l'instance est illisible : %v", i+1, err)
			continue
		}
		subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
		if err != nil {
			a.failf("le sujet du mail n°%d reçu par le serveur d'envoi de l'instance est illisible : %v", i+1, err)
		}
		text, err := readableText(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), msg.Body)
		if err != nil {
			a.failf("le texte du mail n°%d reçu par le serveur d'envoi de l'instance est illisible : %v", i+1, err)
		}
		out = append(out, instanceMail{
			sentMail: sentMail{
				login:        m.login,
				envelopeFrom: m.mailFrom,
				envelopeTo:   m.rcptTo,
				from:         addressesIn(msg.Header, "From"),
				to:           addressesIn(msg.Header, "To"),
				subject:      subject,
			},
			text: text,
		})
	}
	return out
}

// countTo is how many mails the server took for this address so far,
// without reading them: what the poll below looks at.
func (o *instanceOutbox) countTo(email string) int {
	s := o.server
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, m := range s.received {
		for _, rcpt := range m.rcptTo {
			if strings.EqualFold(rcpt, email) {
				n++
				break
			}
		}
	}
	return n
}

// mailsTo is the mails among these that are addressed to email, on the
// envelope (who the server delivers it to) or in the To header (who the
// recipient reads it is for).
func mailsTo(all []instanceMail, email string) []instanceMail {
	var out []instanceMail
	for _, m := range all {
		if containsAddress(m.envelopeTo, email) || containsAddress(m.to, email) {
			out = append(out, m)
		}
	}
	return out
}

func containsAddress(addrs []string, want string) bool {
	for _, a := range addrs {
		if strings.EqualFold(a, want) {
			return true
		}
	}
	return false
}

// waitForMailsTo waits until the server has taken n mails for email, at most
// resetMailWait, and returns the mails to that address, oldest first. It stops
// the scenario when they do not come: what follows would read a link that is
// not there.
func (o *instanceOutbox) waitForMailsTo(email string, n int) []instanceMail {
	a := o.app
	a.t.Helper()
	deadline := time.Now().Add(resetMailWait)
	for o.countTo(email) < n && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if got := o.countTo(email); got < n {
		a.fatalf("le mail n°%d pour %s n'est pas arrivé au serveur d'envoi de l'instance en %s (%s ; il a reçu : %s)", n, email, resetMailWait, o.server.seen(), describeInstanceMails(o.mails()))
	}
	return mailsTo(o.mails(), email)
}

// describeInstanceMails is the mails a server took, in a failure message.
func describeInstanceMails(list []instanceMail) string {
	if len(list) == 0 {
		return "aucun mail"
	}
	parts := make([]string, 0, len(list))
	for _, m := range list {
		parts = append(parts, m.String())
	}
	return strings.Join(parts, " ; ")
}

// resetLinkPattern finds the link of the mail in its text, query included.
// The characters are those a URL carries unescaped; a period or a comma that
// ends a sentence after the link is trimmed off below, as a mail program does
// when it makes the link clickable.
var resetLinkPattern = regexp.MustCompile(regexp.QuoteMeta(resetAppBaseURL+resetLinkPath+"?") + `[A-Za-z0-9\-._~%=&]+`)

// linkIn is the token of the link in this mail, as the page the link opens
// reads it from the address. It stops the scenario when the mail has no such
// link, or links that carry different tokens: the person would not know which
// one to follow.
func (o *instanceOutbox) linkIn(m instanceMail) string {
	a := o.app
	a.t.Helper()
	first := ""
	tokens := map[string]bool{}
	for _, raw := range resetLinkPattern.FindAllString(m.text, -1) {
		raw = strings.TrimRight(raw, ".,")
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		token := u.Query().Get(resetLinkParam)
		if token == "" {
			continue
		}
		if first == "" {
			first = token
		}
		tokens[token] = true
	}
	if first == "" {
		a.fatalf("le mail %s devrait contenir un lien %s%s?%s=..., pour changer le mot de passe, il n'en contient pas. Son texte : %q", m, resetAppBaseURL, resetLinkPath, resetLinkParam, excerpt(m.text))
	}
	if len(tokens) > 1 {
		a.fatalf("le mail %s contient %d liens différents pour changer le mot de passe, il devrait n'en contenir qu'un. Son texte : %q", m, len(tokens), excerpt(m.text))
	}
	return first
}

// excerpt is the start of a text, enough for a failure message.
func excerpt(s string) string {
	const max = 800
	if len(s) <= max {
		return s
	}
	return s[:max] + " [...]"
}

// readableText is the text of a message or of one of its parts: every
// text/* part, in order, decoded from its Content-Transfer-Encoding. A
// multipart is walked part by part; anything else (an image, a file) is not
// text the person reads, and adds nothing.
func readableText(contentType, transferEncoding string, body io.Reader) (string, error) {
	mediaType, params := "text/plain", map[string]string{}
	if contentType != "" {
		var err error
		if mediaType, params, err = mime.ParseMediaType(contentType); err != nil {
			return "", fmt.Errorf("Content-Type %q : %w", contentType, err)
		}
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		// NextRawPart, not NextPart: NextPart decodes quoted-printable on its
		// own and drops the header, and every part is decoded below, once.
		r := multipart.NewReader(body, params["boundary"])
		var b strings.Builder
		for {
			part, err := r.NextRawPart()
			if err == io.EOF {
				return b.String(), nil
			}
			if err != nil {
				return "", fmt.Errorf("partie de %s : %w", mediaType, err)
			}
			text, err := readableText(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part)
			if err != nil {
				return "", err
			}
			b.WriteString(text)
			b.WriteString("\n")
		}
	}
	if !strings.HasPrefix(mediaType, "text/") {
		return "", nil
	}
	var r io.Reader
	switch enc := strings.ToLower(strings.TrimSpace(transferEncoding)); enc {
	case "quoted-printable":
		r = quotedprintable.NewReader(body)
	case "base64":
		// The decoder skips the line breaks a mail wraps base64 in.
		r = base64.NewDecoder(base64.StdEncoding, body)
	case "", "7bit", "8bit", "binary":
		r = body
	default:
		return "", fmt.Errorf("Content-Transfer-Encoding inconnu : %q", enc)
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("décodage de %s (%s) : %w", mediaType, transferEncoding, err)
	}
	return string(raw), nil
}

// ---------------------------------------------------------------------------
// What the person does
// ---------------------------------------------------------------------------

// rawAnswer is what the server said to one request, byte for byte: what a
// sentence about two answers being exactly the same compares.
type rawAnswer struct {
	code int
	body []byte
}

func (r rawAnswer) String() string {
	return fmt.Sprintf("%d %q", r.code, strings.TrimSpace(string(r.body)))
}

// answer is the same reply as the harness reads it elsewhere: the status and
// the JSON body.
func (r rawAnswer) answer() answer {
	var out map[string]interface{}
	_ = json.Unmarshal(r.body, &out)
	if out == nil && len(r.body) > 0 {
		out = map[string]interface{}{"_raw": string(r.body)}
	}
	return answer{code: r.code, body: out}
}

// callRaw is call, keeping the body as the server wrote it.
func (v visitor) callRaw(method, path string, body interface{}) rawAnswer {
	a := v.app
	a.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		a.fatalf("encodage de la requête %s %s : %v", method, path, err)
	}
	req, err := http.NewRequest(method, a.server.URL+path, bytes.NewReader(raw))
	if err != nil {
		a.fatalf("requête %s %s : %v", method, path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Real-IP", v.addr)
	if v.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+v.bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.fatalf("appel %s %s : %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		a.fatalf("lecture de la réponse de %s %s : %v", method, path, err)
	}
	return rawAnswer{code: resp.StatusCode, body: data}
}

// expectResetOffered checks what the landing page reads at boot to decide
// whether to offer "Mot de passe oublié ?": the passwordReset field of
// GET /api/config/status, which must be there, yes or no.
func (v visitor) expectResetOffered(want bool) {
	a := v.app
	a.t.Helper()
	got := v.call(http.MethodGet, "/api/config/status", nil)
	if got.code != http.StatusOK {
		a.failf("la page d'accueil ne peut pas savoir si elle doit proposer « Mot de passe oublié ? » : GET /api/config/status a répondu %s", got)
		return
	}
	offered, ok := got.body["passwordReset"].(bool)
	switch {
	case !ok:
		a.failf("la page d'accueil ne peut pas savoir si elle doit proposer « Mot de passe oublié ? » : GET /api/config/status n'a pas de champ passwordReset à oui ou non (il répond %v)", got.body)
	case want && !offered:
		a.failf("sur une instance qui a un serveur d'envoi, la page d'accueil devrait proposer « Mot de passe oublié ? », GET /api/config/status répond passwordReset: false")
	case !want && offered:
		a.failf("sur une instance sans serveur d'envoi, la page d'accueil ne devrait pas proposer « Mot de passe oublié ? », GET /api/config/status répond passwordReset: true")
	}
}

// forgotPassword is "Mot de passe oublié ?" on the landing page: the address,
// and the request for a link. It returns the answer as the server wrote it.
func (v visitor) forgotPassword(email string) rawAnswer {
	v.app.t.Helper()
	return v.callRaw(http.MethodPost, "/api/auth/password/forgot", map[string]string{"email": email})
}

// expectRequestTaken checks that a request for a link was taken: 202 and the
// status "sent". It stops the scenario otherwise: no mail can follow a
// request the server did not take.
func (v visitor) expectRequestTaken(email string, got rawAnswer) {
	a := v.app
	a.t.Helper()
	status, _ := got.answer().body["status"].(string)
	if got.code != http.StatusAccepted || status != "sent" {
		a.fatalf("la demande d'un nouveau mot de passe pour %s (depuis %s) devrait être prise, 202 avec le statut %q, le serveur a répondu %s", email, v.addr, "sent", got)
	}
}

// receiveResetLink is the whole of asking for a link: "Mot de passe oublié ?"
// for email, the request taken, then the mail that brings the link, the next
// one to arrive for that address. It returns the token the link carries.
func (v visitor) receiveResetLink(outbox *instanceOutbox, email string) string {
	v.app.t.Helper()
	before := outbox.countTo(email)
	v.expectRequestTaken(email, v.forgotPassword(email))
	mails := outbox.waitForMailsTo(email, before+1)
	return outbox.linkIn(mails[before])
}

// choosePassword is the page the link opens: the token it read from the
// address, and the new password typed twice (the page checks they match, the
// server receives one).
func (v visitor) choosePassword(token, password string) answer {
	v.app.t.Helper()
	return v.call(http.MethodPost, "/api/auth/password/reset", map[string]string{"token": token, "password": password})
}

// expectPasswordChanged checks that the page took the new password: 200 and
// the status "reset". what names the attempt.
func (v visitor) expectPasswordChanged(what string, got answer) {
	a := v.app
	a.t.Helper()
	if status, _ := got.body["status"].(string); got.code != http.StatusOK || status != "reset" {
		a.fatalf("%s devrait changer le mot de passe, 200 avec le statut %q, le serveur a répondu %s", what, "reset", got)
	}
}

// expectLinkRefused checks that the page refused the link: 400. what names
// the attempt.
func (v visitor) expectLinkRefused(what string, got answer) {
	a := v.app
	a.t.Helper()
	if got.code != http.StatusBadRequest {
		a.failf("%s devrait être refusé (400), le serveur a répondu %s", what, got)
	}
}

// expectWrongPassword checks that "Se connecter" refused a password as a
// wrong one: 401, what Login answers when the password does not match. Not
// any refusal: a 429 would say nothing about the password. what names the
// attempt.
func (v visitor) expectWrongPassword(what string, got answer) {
	a := v.app
	a.t.Helper()
	if got.code != http.StatusUnauthorized {
		a.failf("%s devrait être refusé comme un mauvais mot de passe (401), le serveur a répondu %s", what, got)
	}
}

// signedInSession is "Se connecter" on another device, and the session it
// opens, checked on the Compte screen. It stops the scenario when the person
// cannot get in: a sentence about a session opened before proves nothing
// without one.
func (v visitor) signedInSession(email, password string) string {
	a := v.app
	a.t.Helper()
	got := v.signIn(email, password)
	token, _ := got.body["accessToken"].(string)
	if got.code != http.StatusOK || token == "" {
		a.fatalf("%s devrait pouvoir se connecter avec son mot de passe (depuis %s), le serveur a répondu %s : le scénario ne prouve rien", email, v.addr, got)
	}
	if profile := v.bearing(token).call(http.MethodGet, "/api/account/profile", nil); profile.code != http.StatusOK {
		a.fatalf("la session de %s (depuis %s) devrait ouvrir l'écran Compte, le serveur a répondu %s : le scénario ne prouve rien", email, v.addr, profile)
	}
	return token
}

// timePassesForResetLinks makes d pass for every link asked for email: each
// request's createdAt and expiresAt moved d into the past, as if it had been
// asked d earlier. Both move, by the same amount, so whatever the code reads
// to judge a link's age, it reads a link d older, and the 30 minutes the code
// grants are its own. It stops the scenario when there is no request to age,
// or one without both dates: time would then pass over nothing.
func (a *testApp) timePassesForResetLinks(email string, d time.Duration) {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	coll := a.h.db.DB.Collection(passwordResetsCollection)
	all, err := coll.CountDocuments(ctx, bson.M{"userId": email})
	if err != nil {
		a.fatalf("lecture des demandes de nouveau mot de passe de %s : %v", email, err)
	}
	dated, err := coll.CountDocuments(ctx, bson.M{
		"userId":    email,
		"createdAt": bson.M{"$type": "date"},
		"expiresAt": bson.M{"$type": "date"},
	})
	if err != nil {
		a.fatalf("lecture des demandes de nouveau mot de passe de %s : %v", email, err)
	}
	if all == 0 {
		a.fatalf("aucune demande de nouveau mot de passe n'est enregistrée pour %s dans %s : le temps ne peut pas passer pour son lien, le scénario ne prouve rien", email, passwordResetsCollection)
	}
	if dated != all {
		a.fatalf("%d des %d demandes de nouveau mot de passe de %s dans %s n'ont pas de date createdAt et expiresAt : le temps ne peut pas passer pour leur lien, le scénario ne prouve rien", all-dated, all, email, passwordResetsCollection)
	}
	ms := d.Milliseconds()
	if _, err := coll.UpdateMany(ctx, bson.M{"userId": email}, mongo.Pipeline{
		{{Key: "$set", Value: bson.M{
			"createdAt": bson.M{"$subtract": bson.A{"$createdAt", ms}},
			"expiresAt": bson.M{"$subtract": bson.A{"$expiresAt", ms}},
		}}},
	}); err != nil {
		a.fatalf("passage de %s sur les demandes de nouveau mot de passe de %s : %v", d, email, err)
	}
}
