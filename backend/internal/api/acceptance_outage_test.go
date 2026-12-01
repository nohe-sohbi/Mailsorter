//go:build acceptance

package api

// A provider that stops answering and answers again, reports by the hundred,
// and time passing.
//
// The snooze sweep (wakeDueSnoozes, snooze.go) works through every account's
// due reports in one pass. The sentences about one mailbox that does not
// answer (scenarios_8_snooze_sweep_test.go) need three things the rest of the
// harness does not have:
//
//   - A provider that can be cut off and put back: providerLine, the address
//     Mailsorter has on file for a person's provider, a relay in front of
//     their own IMAP server (startServer). Cut off, it hangs up on every
//     connection before a word, as a server down behind its address does:
//     Mailsorter's connection fails before any login, so this is a mailbox
//     out of reach, never a password refused (imap.ErrAuth), which the app
//     rightly answers another way.
//   - Reports by the hundred, written the way snoozeIMAP writes them
//     (reportsWaiting): reporting 250 mails one by one through the app is 250
//     moves on a server, for a setup no sentence looks at.
//   - Time passing (timePasses): the app reads no clock a scenario can turn,
//     so the dates the database holds are moved instead.

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
	"github.com/nohe-sohbi/mailsorter/backend/internal/snooze"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// ---------------------------------------------------------------------------
// A provider out of reach
// ---------------------------------------------------------------------------

// providerLine is the address a person's provider is reached at, by
// Mailsorter and by every other mail program of theirs: a relay on 127.0.0.1
// in front of their own IMAP server. It forwards each connection as it comes,
// TLS included, so the certificate and the login are the server's own, until
// it goes silent; then again once it answers again.
type providerLine struct {
	p      *imapPerson
	ln     net.Listener
	server string // host:port of the person's own server, behind the line

	mu     sync.Mutex
	silent bool
	open   map[net.Conn]struct{}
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
// line is silent, forwarded to the server otherwise.
func (l *providerLine) serve() {
	for {
		c, err := l.ln.Accept()
		if err != nil {
			// The line closed: the scenario is over.
			return
		}
		if !l.track(c) {
			_ = c.Close()
			continue
		}
		go l.forward(c)
	}
}

// track records a connection of the line, so that going silent can cut it,
// and says whether the line still answers. A connection the line refuses is
// not recorded.
func (l *providerLine) track(c net.Conn) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.silent {
		return false
	}
	l.open[c] = struct{}{}
	return true
}

// drop closes a connection of the line and forgets it.
func (l *providerLine) drop(c net.Conn) {
	l.mu.Lock()
	delete(l.open, c)
	l.mu.Unlock()
	_ = c.Close()
}

// forward relays one connection to the server, both ways, until either side
// closes it. Closing both ends the other direction too.
func (l *providerLine) forward(c net.Conn) {
	defer l.drop(c)
	s, err := net.DialTimeout("tcp", l.server, 5*time.Second)
	if err != nil {
		return
	}
	if !l.track(s) {
		_ = s.Close()
		return
	}
	defer l.drop(s)
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(s, c); done <- struct{}{} }()
	go func() { _, _ = io.Copy(c, s); done <- struct{}{} }()
	<-done
}

// goesSilent is the provider going down: from now on the line hangs up on
// every connection before the server says a word, and the connections open
// through it are cut. Then it checks that a mail program no longer gets an
// answer there: a sentence about a mailbox that does not answer proves
// nothing about one that does.
func (l *providerLine) goesSilent() {
	a := l.p.app
	a.t.Helper()
	l.mu.Lock()
	l.silent = true
	for c := range l.open {
		_ = c.Close()
	}
	l.open = map[net.Conn]struct{}{}
	l.mu.Unlock()

	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", l.ln.Addr().String(),
		&tls.Config{ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12})
	if err == nil {
		_ = conn.Close()
		a.fatalf("le serveur IMAP de %s devrait ne plus répondre, un logiciel de messagerie le joint encore : le scénario ne prouve rien (à corriger dans acceptance_outage_test.go)", l.p.email)
	}
}

// answersAgain is the provider back: the line forwards again. Then it checks
// that a mail program opens the mailbox again through it (otherProgram stops
// the scenario when it does not): a sentence about a mailbox back proves
// nothing about one still out of reach.
func (l *providerLine) answersAgain() {
	l.p.app.t.Helper()
	l.mu.Lock()
	l.silent = false
	l.mu.Unlock()
	c := l.p.otherProgram()
	_ = c.Close()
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
