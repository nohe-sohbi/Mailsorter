//go:build acceptance

package api

// A provider that stops answering and answers again, reports by the hundred,
// and time passing.
//
// The snooze sweep (wakeDueSnoozes, snooze.go) works through every account's
// due reports in one pass. The sentences about one mailbox that does not
// answer (scenarios_8_snooze_sweep_test.go) need what the rest of the harness
// does not have:
//
//   - A provider that can be cut off and put back: providerLine, the address
//     Mailsorter has on file for a person's provider, a relay in front of
//     their own IMAP server (startServer). It stops answering in one of the
//     ways "ne répond plus" covers (outages): it hangs up on every connection
//     before a word, as a server down behind its address does; or it lets a
//     program in, LOGIN and the list of its folders, then hangs up, or says
//     nothing more, at the first folder the program opens, as a server that
//     breaks down once the mailbox is open. None is a password refused
//     (imap.ErrAuth), which the app rightly answers another way. A sentence
//     is played once per way (inEachOutage), and stays one line of the
//     report.
//   - Reports by the hundred, written the way snoozeIMAP writes them
//     (reportsWaiting): reporting 250 mails one by one through the app is 250
//     moves on a server, for a setup no sentence looks at.
//   - Time passing (timePasses): the app reads no clock a scenario can turn,
//     so the dates the database holds are moved instead.
//   - Passes that do not wait half a minute on a silent mailbox
//     (sweepGivesEachMailbox), for a sentence about what many such passes
//     leave behind, never for a pass a sentence times.

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
	"github.com/nohe-sohbi/mailsorter/backend/internal/snooze"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// ---------------------------------------------------------------------------
// A provider that stops answering
// ---------------------------------------------------------------------------

// outage is how a provider answers the connections made to it: as usual, or
// in one of the ways it stops answering. Each way holds for every program,
// Mailsorter and the person's own mail program alike.
type outage int

const (
	// answering: every connection goes through to the server.
	answering outage = iota
	// hangsUp: every connection hung up before the server says a word, as a
	// server down behind its address. Mailsorter cannot even log in.
	hangsUp
	// cutsAfterLogin: the server greets, takes LOGIN and lists its folders,
	// all a program asks to open a mailbox, then hangs up at the first
	// folder the program opens (SELECT, or EXAMINE: no mail is read or moved
	// before one), that command not passed on. Mailsorter's session opens,
	// and its first command on a mail fails.
	cutsAfterLogin
	// silentAfterLogin: the same opening, then at that first folder the
	// server says nothing more, the connection left open, as a server that
	// hangs. Mailsorter's session opens, and its first command on a mail
	// waits for an answer that never comes.
	silentAfterLogin
)

// outages are the ways a provider stops answering that the sentences mean by
// "ne répond plus": out of reach, and reached but failing once the mailbox is
// open, abruptly or in silence. What the app learns of the mailbox differs in
// each (no session, a session whose connection drops, a session that waits),
// and a sentence that says "ne répond plus" holds for all three.
var outages = []outage{hangsUp, cutsAfterLogin, silentAfterLogin}

// String names the way in a subtest's name, so that one way can be run alone
// (-run '.../coupe').
func (o outage) String() string {
	switch o {
	case hangsUp:
		return "raccroche"
	case cutsAfterLogin:
		return "coupe après LOGIN"
	case silentAfterLogin:
		return "se tait après LOGIN"
	}
	return "répond"
}

// said is the way in a failure message, after "sa boîte ne répond plus".
func (o outage) said() string {
	switch o {
	case hangsUp:
		return "son serveur raccroche avant le moindre mot"
	case cutsAfterLogin:
		return "son serveur accepte la connexion, puis coupe dès qu'on ouvre un dossier"
	case silentAfterLogin:
		return "son serveur accepte la connexion, puis se tait dès qu'on ouvre un dossier"
	}
	return "son serveur répond"
}

// inEachOutage plays a sentence about a mailbox that does not answer once
// for each way of not answering (outages), each on an app of its own, as a
// subtest named after the way. The sentence stays one line of the report,
// its failures gathered there, each naming its way: it is OK only when it
// holds for every way.
func (a *testApp) inEachOutage(play func(app *testApp, way outage)) {
	a.t.Helper()
	for _, way := range outages {
		way := way
		a.t.Run(way.String(), func(t *testing.T) {
			app := newTestApp(t, a.res)
			play(app, way)
			app.checkFakeGmail()
		})
	}
}

// providerLine is the address a person's provider is reached at, by
// Mailsorter and by every other mail program of theirs: a relay on 127.0.0.1
// in front of their own IMAP server. It serves the server's own certificate
// (imapServerTLS) and passes each connection on to the server over TLS, so
// that it reads the commands it passes, until it stops answering (way).
type providerLine struct {
	p      *imapPerson
	ln     net.Listener
	server string // host:port of the person's own server, behind the line

	mu   sync.Mutex
	way  outage
	open map[net.Conn]struct{}
}

// imapPersonOnLine signs a person up as imapPerson does, their provider
// reached through a providerLine: the mail_accounts row points at the line,
// and so does otherProgram. A server that does not answer answers nobody.
func (a *testApp) imapPersonOnLine(email string) (*imapPerson, *providerLine) {
	a.t.Helper()
	p := a.imapAccount(email)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		a.fatalf("ouverture de l'adresse du fournisseur de %s : %v", email, err)
	}
	line := &providerLine{
		p:      p,
		ln:     ln,
		server: net.JoinHostPort("127.0.0.1", strconv.Itoa(p.port)),
		open:   map[net.Conn]struct{}{},
	}
	go line.serve()
	a.t.Cleanup(line.close)
	// From here on the person's port is the line's: connectMailbox writes it
	// in the row Mailsorter dials, and otherProgram dials it too.
	p.port = ln.Addr().(*net.TCPAddr).Port
	p.connectMailbox()
	return p, line
}

// serve takes every connection made to the line: hung up at once while the
// provider hangs up, passed on to the server otherwise, in the way the
// provider answers when it came.
func (l *providerLine) serve() {
	for {
		c, err := l.ln.Accept()
		if err != nil {
			// The line closed: the scenario is over.
			return
		}
		way, ok := l.track(c)
		if !ok {
			_ = c.Close()
			continue
		}
		go l.forward(c, way)
	}
}

// track records a connection of the line, so that a change of the provider
// can cut it, and gives the way the provider answers now, and whether it
// takes connections at all. A connection the line hangs up on is not
// recorded.
func (l *providerLine) track(c net.Conn) (outage, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.way == hangsUp {
		return l.way, false
	}
	l.open[c] = struct{}{}
	return l.way, true
}

// drop closes a connection of the line and forgets it.
func (l *providerLine) drop(c net.Conn) {
	l.mu.Lock()
	delete(l.open, c)
	l.mu.Unlock()
	_ = c.Close()
}

// opensFolder says whether these bytes from a program hold the command that
// opens a folder: SELECT, or EXAMINE, which opens it read-only.
func opensFolder(b []byte) bool {
	up := bytes.ToUpper(b)
	return bytes.Contains(up, []byte(" SELECT ")) || bytes.Contains(up, []byte(" EXAMINE "))
}

// forward passes one connection on to the server, both ways, over TLS on
// both sides, until either side closes it or the way the provider answers
// stops it: cutsAfterLogin hangs up at the first folder the program opens,
// silentAfterLogin passes nothing more on, either way, from there. Closing
// both ends the other direction too.
func (l *providerLine) forward(c net.Conn, way outage) {
	defer l.drop(c)
	raw, err := net.DialTimeout("tcp", l.server, 5*time.Second)
	if err != nil {
		return
	}
	if _, ok := l.track(raw); !ok {
		_ = raw.Close()
		return
	}
	defer l.drop(raw)
	program := tls.Server(c, imapServerTLS)
	server := tls.Client(raw, &tls.Config{ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12})

	var mute atomic.Bool
	done := make(chan struct{}, 2)
	go func() {
		// What the server says, to the program, until the line goes mute.
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 4096)
		for {
			n, err := server.Read(buf)
			if n > 0 && !mute.Load() {
				if _, werr := program.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		// What the program asks, to the server, up to the first folder it
		// opens while the provider fails once a mailbox is open. Still read
		// once mute, so the program's writes do not block.
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 4096)
		for {
			n, err := program.Read(buf)
			if n > 0 && !mute.Load() {
				switch {
				case way == cutsAfterLogin && opensFolder(buf[:n]):
					return
				case way == silentAfterLogin && opensFolder(buf[:n]):
					mute.Store(true)
				default:
					if _, werr := server.Write(buf[:n]); werr != nil {
						return
					}
				}
			}
			if err != nil {
				return
			}
		}
	}()
	<-done
}

// becomes makes the provider answer in this way from the next connection on,
// and cuts the connections open: those of a provider that goes down die with
// it, and those made while it was down end when it answers again.
func (l *providerLine) becomes(way outage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.way = way
	for c := range l.open {
		_ = c.Close()
	}
	l.open = map[net.Conn]struct{}{}
}

// stopsAnswering is the provider going down, in this way. Then it checks that
// a mail program no longer gets an answer there, in that very way: a sentence
// about a mailbox that does not answer proves nothing about one that does,
// and a way of not answering proves nothing about another.
func (l *providerLine) stopsAnswering(way outage) {
	a := l.p.app
	a.t.Helper()
	l.becomes(way)

	address := l.ln.Addr().String()
	if way == hangsUp {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", address,
			&tls.Config{ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12})
		if err == nil {
			_ = conn.Close()
			a.fatalf("le serveur IMAP de %s devrait ne plus répondre (%s), un logiciel de messagerie le joint encore : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email, way.said())
		}
		return
	}

	// Let in, then failing at the first folder opened.
	c, err := imapclient.DialTLS(address, &imapclient.Options{
		TLSConfig: &tls.Config{ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12},
	})
	if err != nil {
		a.fatalf("le serveur IMAP de %s devrait accepter la connexion avant de flancher (%s), un logiciel de messagerie ne le joint pas : %v : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email, way.said(), err)
	}
	defer c.Close()
	if err := c.Login(l.p.mailboxAddress(), l.p.appPasswordOnServer()).Wait(); err != nil {
		a.fatalf("le serveur IMAP de %s devrait accepter le LOGIN avant de flancher (%s), il le refuse : %v : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email, way.said(), err)
	}
	if _, err := c.List("", "*", nil).Collect(); err != nil {
		a.fatalf("le serveur IMAP de %s devrait donner la liste de ses dossiers avant de flancher (%s), il ne la donne pas : %v : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email, way.said(), err)
	}
	switch way {
	case cutsAfterLogin:
		// Hung up: the command fails at once.
		answered, err := selectWithin(c, serverInbox, 5*time.Second)
		got := ""
		switch {
		case !answered:
			got = "n'a aucune réponse en 5 s"
		case err == nil:
			got = "ouvre le dossier"
		}
		if got != "" {
			a.fatalf("le serveur IMAP de %s devrait couper la connexion à l'ouverture d'un dossier (%s), un logiciel de messagerie qui ouvre %q %s : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email, way.said(), serverInbox, got)
		}
	case silentAfterLogin:
		// Silent: no answer at all, neither an opened folder nor a cut.
		if answered, err := selectWithin(c, serverInbox, time.Second); answered {
			a.fatalf("le serveur IMAP de %s devrait se taire à l'ouverture d'un dossier (%s), un logiciel de messagerie qui ouvre %q reçoit encore une réponse (erreur : %v) : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email, way.said(), serverInbox, err)
		}
	}
}

// selectWithin opens a folder on c and waits for the server's answer at most
// limit: answered is false when none came in time, err is the answer's error
// (nil when the folder opened).
func selectWithin(c *imapclient.Client, folder string, limit time.Duration) (answered bool, err error) {
	done := make(chan error, 1)
	go func() {
		_, err := c.Select(folder, nil).Wait()
		done <- err
	}()
	select {
	case err := <-done:
		return true, err
	case <-time.After(limit):
		return false, nil
	}
}

// answersAgain is the provider back: the line passes everything on again.
// Then it checks that a mail program opens the mailbox again through it, its
// inbox included (stops the scenario when it does not): a sentence about a
// mailbox back proves nothing about one still out of reach.
func (l *providerLine) answersAgain() {
	a := l.p.app
	a.t.Helper()
	l.becomes(answering)
	c := l.p.otherProgram()
	defer c.Close()
	if answered, err := selectWithin(c, serverInbox, 5*time.Second); !answered || err != nil {
		a.fatalf("le serveur IMAP de %s devrait répondre de nouveau, un logiciel de messagerie n'y ouvre pas %q (réponse : %v, erreur : %v) : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email, serverInbox, answered, err)
	}
}

// close shuts the line and every connection through it, at the end of the
// scenario.
func (l *providerLine) close() {
	_ = l.ln.Close()
	l.mu.Lock()
	defer l.mu.Unlock()
	for c := range l.open {
		_ = c.Close()
	}
	l.open = map[net.Conn]struct{}{}
}

// ---------------------------------------------------------------------------
// Reports by the hundred
// ---------------------------------------------------------------------------

// reportsWaiting gives this person n reports made now, due at wakeAt, each
// written as snoozeIMAP writes a report of the mailbox connected now: its
// generation, the folder "Plus tard", the number the mail has there, its
// Message-ID header, its sender and its subject. Nothing moves on their
// server: the sentences that need hundreds of reports look at what the sweep
// does while the mailbox does not answer, never at those mails. It stops the
// scenario when the database does not then hold n reports of theirs still
// scheduled.
func (p *imapPerson) reportsWaiting(n int, wakeAt time.Time) {
	a := p.app
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var account models.MailAccount
	if err := a.h.db.MailAccounts().FindOne(ctx, bson.M{"userId": p.email}).Decode(&account); err != nil {
		a.fatalf("la boîte IMAP de %s n'est pas enregistrée, ses reports n'auraient pas de boîte : %v", p.email, err)
	}
	gen := generationOf(provider.Transport(account.Transport), account)
	if gen == "" {
		a.fatalf("la boîte de %s devrait être une boîte IMAP, ses reports n'auraient pas de boîte : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", p.email)
	}
	now := time.Now()
	rows := make([]interface{}, 0, n)
	for i := 1; i <= n; i++ {
		rows = append(rows, models.Snooze{
			UserID:          p.email,
			MessageID:       strconv.Itoa(i),
			From:            "Rappels <rappel@agenda.fr>",
			Subject:         fmt.Sprintf("Rappel n°%d", i),
			WakeAt:          wakeAt,
			Status:          snooze.StatusScheduled,
			Folder:          snoozeFolderName,
			FolderUID:       strconv.Itoa(i),
			HeaderMessageID: fmt.Sprintf("<rappel-%d@agenda.fr>", i),
			CreatedAt:       now,
			UpdatedAt:       now,
			Generation:      gen,
		})
	}
	if _, err := a.h.db.Snoozes().InsertMany(ctx, rows); err != nil {
		a.fatalf("enregistrement des %d mails reportés de %s : %v", n, p.email, err)
	}
	held, err := a.h.db.Snoozes().CountDocuments(ctx, bson.M{"userId": p.email, "status": snooze.StatusScheduled})
	if err != nil || held != int64(n) {
		a.fatalf("la base devrait tenir %d mails reportés et prévus pour %s, elle en tient %d (%v) : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", n, p.email, held, err)
	}
}

// reportsDue is how many reports of this person are scheduled with their hour
// passed: the ones the sweep has to bring back.
func (p *imapPerson) reportsDue() int64 {
	a := p.app
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	n, err := a.h.db.Snoozes().CountDocuments(ctx, bson.M{
		"userId": p.email, "status": snooze.StatusScheduled, "wakeAt": bson.M{"$lte": time.Now()},
	})
	if err != nil {
		a.fatalf("lecture des mails reportés de %s : %v", p.email, err)
	}
	return n
}

// ---------------------------------------------------------------------------
// Time passing
// ---------------------------------------------------------------------------

// timePasses is d going by for the app, with nothing run meanwhile: every date
// the database holds, in every collection and at any depth, moved d into the
// past. The app reads no clock a scenario can turn (see timeComesForSnoozes),
// so to the app this is d gone by since everything it wrote: the hour of a
// report, the moment a mailbox was connected, and whatever it keeps of when
// it last tried a mailbox, wherever in the database it keeps it. What the app
// keeps in memory only does not see the time pass. A date never set (Go's
// zero time) stays unset.
func (a *testApp) timePasses(d time.Duration) {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	names, err := a.h.db.DB.ListCollectionNames(ctx, bson.D{{Key: "type", Value: "collection"}})
	if err != nil {
		a.fatalf("le temps ne passe pas : lecture des collections de la base : %v", err)
	}
	for _, name := range names {
		if strings.HasPrefix(name, "system.") {
			continue
		}
		coll := a.h.db.DB.Collection(name)
		cur, err := coll.Find(ctx, bson.D{})
		if err != nil {
			a.fatalf("le temps ne passe pas : lecture de %s : %v", name, err)
		}
		var docs []bson.D
		if err := cur.All(ctx, &docs); err != nil {
			a.fatalf("le temps ne passe pas : lecture de %s : %v", name, err)
		}
		for _, doc := range docs {
			moved, changed := movedBack(doc, d)
			if !changed {
				continue
			}
			id, ok := idOf(doc)
			if !ok {
				a.fatalf("le temps ne passe pas : un document de %s n'a pas d'_id", name)
			}
			if _, err := coll.ReplaceOne(ctx, bson.D{{Key: "_id", Value: id}}, moved); err != nil {
				a.fatalf("le temps ne passe pas : réécriture d'un document de %s : %v", name, err)
			}
		}
	}
}

// idOf is the _id of a document, and whether it has one.
func idOf(doc bson.D) (interface{}, bool) {
	for _, e := range doc {
		if e.Key == "_id" {
			return e.Value, true
		}
	}
	return nil, false
}

// zeroDate is how the driver stores Go's zero time: a date never set.
var zeroDate = primitive.NewDateTimeFromTime(time.Time{})

// movedBack is v with every date in it moved d into the past, and whether
// there was one.
func movedBack(v interface{}, d time.Duration) (interface{}, bool) {
	switch x := v.(type) {
	case primitive.DateTime:
		if x == zeroDate {
			return x, false
		}
		return primitive.NewDateTimeFromTime(x.Time().Add(-d)), true
	case bson.D:
		out := make(bson.D, len(x))
		changed := false
		for i, e := range x {
			value, c := movedBack(e.Value, d)
			out[i] = bson.E{Key: e.Key, Value: value}
			changed = changed || c
		}
		return out, changed
	case bson.M:
		out := make(bson.M, len(x))
		changed := false
		for k, e := range x {
			value, c := movedBack(e, d)
			out[k] = value
			changed = changed || c
		}
		return out, changed
	case bson.A:
		out := make(bson.A, len(x))
		changed := false
		for i, e := range x {
			value, c := movedBack(e, d)
			out[i] = value
			changed = changed || c
		}
		return out, changed
	}
	return v, false
}

// ---------------------------------------------------------------------------
// The time the sweep gives a mailbox
// ---------------------------------------------------------------------------

// sweepGivesEachMailbox sets the time the sweep gives each mailbox
// (snoozeAccountBound, 30 s in the app) to d, until the returned function
// puts the app's own back, or the scenario ends. Only for passes whose
// length no sentence speaks of: a mailbox silent once open holds each pass
// that long, and a sentence about what pass after pass of it leaves behind
// would otherwise wait half a minute a pass. A pass a sentence times (one
// "à l'heure", one "dès qu'elle répond de nouveau") runs with the app's own.
func (a *testApp) sweepGivesEachMailbox(d time.Duration) (restore func()) {
	a.t.Helper()
	own := snoozeAccountBound
	snoozeAccountBound = d
	put := func() { snoozeAccountBound = own }
	a.t.Cleanup(put)
	return put
}
