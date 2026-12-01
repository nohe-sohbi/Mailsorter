//go:build acceptance

package api

// The order of the report sweep across passes, on the acceptance harness (a
// real MongoDB, real IMAP servers behind relays that can go silent). Wiring,
// like wiring_snooze_test.go: not in the report.
// `scripts/scenarios.sh -run '^TestAcceptance'` runs it, and so does CI.

import (
	"fmt"
	"testing"
	"time"
)

// Mailboxes silent once open, each with a single report older than yours,
// enough of them to use up a pass two at a time: the last wake of each loses
// its connection, and that sets it aside; set aside, it goes after everyone
// else at the next passes, including one a pass ran out of time before trying
// again. So your report comes back at the third pass, whatever how many
// providers are down. Without that, the first two would come first again at
// the third pass, and your mail would wait as long as they are down.
func TestAcceptance_SnoozeSweepPutsSilentMailboxesLast(t *testing.T) {
	app := newTestApp(t, &scenarioResult{theme: "hors rapport"})
	// A pass of 1.5 s, a mailbox given 1 s: two silent mailboxes use it up.
	app.sweepGivesEachMailbox(time.Second)
	own := snoozeSweepTimeout
	snoozeSweepTimeout = 1500 * time.Millisecond
	t.Cleanup(func() { snoozeSweepTimeout = own })

	silent := make([]string, 4)
	for i := range silent {
		silent[i] = fmt.Sprintf("muette%d@exemple.org", i+1)
		person, line := app.imapPersonOnLine(silent[i])
		person.reportsWaiting(1, time.Now().Add(time.Minute))
		line.stopsAnswering(silentAfterLogin)
	}
	app.timePasses(time.Hour)

	moi, uids := syncedIMAPInbox(app, bankStatement, shopOrder)
	reportedOnIMAP(moi, uids[1], shopOrder)

	// Pass 1: the first two silent mailboxes use it up.
	moi.timeComesForSnoozes()
	expectReported(moi, shopOrder)
	// Pass 2: the next two use it up, the first two put last.
	app.h.wakeDueSnoozes()
	expectReported(moi, shopOrder)
	if got := len(app.h.silentAtLastSweep()); got != len(silent) {
		app.failf("après deux passages, les %d boîtes muettes devraient passer après les autres, %d le font : %v", len(silent), got, app.h.silentAtLastSweep())
	}
	// Pass 3: all four go last, yours comes first.
	app.h.wakeDueSnoozes()

	expectUnreadInServerInbox(moi, shopOrder)
	expectNotReported(moi, shopOrder, "les boîtes muettes passent après les autres")
}
