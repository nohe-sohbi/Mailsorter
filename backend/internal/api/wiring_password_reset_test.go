//go:build acceptance

package api

// The forgotten password under a burst, on the acceptance harness (a real
// MongoDB and the fake sending server). Wiring, not in the report:
// `scripts/scenarios.sh -run '^TestAcceptance'` runs it, and so does CI.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// Five simultaneous requests for one address, from five visitors: at most
// three mails leave (the hourly cap), the newest link still works, and a
// sixth request within the hour sends nothing. Before requests were
// serialized, a burst spent every link it made and filled the cap.
func TestAcceptance_ResetBurstKeepsTheNewestLinkAlive(t *testing.T) {
	app := newTestApp(t, &scenarioResult{theme: "hors rapport"})
	outbox := app.instanceSendsMail()
	const email = "rafale@exemple.fr"
	app.accountWithPassword(email, "ancien-mot-de-passe")

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			app.visitorFrom(fmt.Sprintf("203.0.113.%d", 10+i)).forgotPassword(email)
		}(i)
	}
	wg.Wait()
	mails := outbox.waitForMailsTo(email, 1)
	time.Sleep(resetNoMailWait)
	mails = mailsTo(outbox.mails(), email)
	if len(mails) > resetMailsPerHour {
		t.Fatalf("a burst of 5 requests sent %d mails, want at most %d", len(mails), resetMailsPerHour)
	}

	newest := outbox.linkIn(mails[len(mails)-1])
	got := app.visitorFrom("198.51.100.20").choosePassword(newest, "nouveau-mot-de-passe")
	if got.code != 200 {
		t.Fatalf("the newest link of a burst answered %d %v, want 200: the burst spent it", got.code, got.body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var row struct {
		CreatedAt time.Time `bson:"createdAt"`
		PurgeAt   time.Time `bson:"purgeAt"`
	}
	if err := app.h.db.PasswordResets().FindOne(ctx, bson.M{"userId": email}).Decode(&row); err != nil {
		t.Fatalf("reading a stored request: %v", err)
	}
	if life := row.PurgeAt.Sub(row.CreatedAt); life < time.Hour {
		t.Errorf("a stored request lives %v, want at least an hour, the window the cap counts over", life)
	}

	// The TTL that makes rows live an hour is on purgeAt, not on the
	// 30-minute expiresAt: a TTL on expiresAt would let the cap count only
	// half an hour.
	cursor, err := app.h.db.PasswordResets().Indexes().List(ctx)
	if err != nil {
		t.Fatalf("listing the indexes of password_resets: %v", err)
	}
	var indexes []bson.M
	if err := cursor.All(ctx, &indexes); err != nil {
		t.Fatalf("reading the indexes of password_resets: %v", err)
	}
	ttlOn := ""
	for _, idx := range indexes {
		if _, ok := idx["expireAfterSeconds"]; ok {
			if keys, ok := idx["key"].(bson.M); ok {
				for k := range keys {
					ttlOn = k
				}
			}
		}
	}
	if ttlOn != "purgeAt" {
		t.Errorf("the TTL index of password_resets is on %q, want purgeAt", ttlOn)
	}

	// Past the cap within the hour: the request is taken (202, after the
	// per-address throttle has refilled) and nothing is sent.
	if len(mails) == resetMailsPerHour {
		before := len(mails)
		time.Sleep(4 * time.Second)
		got := app.visitorFrom("198.51.100.21").forgotPassword(email)
		if got.code != 202 {
			t.Fatalf("a request after the burst answered %s, want 202: the cap must answer as usual", got)
		}
		time.Sleep(resetNoMailWait)
		if after := len(mailsTo(outbox.mails(), email)); after != before {
			t.Errorf("a request past the hourly cap sent a mail (%d then %d)", before, after)
		}
	}
}
