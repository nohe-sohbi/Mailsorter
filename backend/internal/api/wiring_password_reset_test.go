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

	if len(mails) == resetMailsPerHour {
		before := len(mails)
		app.visitorFrom("198.51.100.21").forgotPassword(email)
		time.Sleep(resetNoMailWait)
		if after := len(mailsTo(outbox.mails(), email)); after != before {
			t.Errorf("a request past the hourly cap sent a mail (%d then %d)", before, after)
		}
	}
}
