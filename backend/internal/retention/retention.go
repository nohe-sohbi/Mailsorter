// Package retention says how long Mailsorter keeps what it copied or wrote
// about a person: the copies of their mails that left the inbox, their action
// history, the AI's analyses and proposals. Each person chooses, and the
// default is to keep everything, because an erasure cannot be taken back and
// must never happen to someone who did not ask for it.
//
// It is pure, like every package that decides something here: the choices a
// person may make and the date before which their data goes. Reading the
// accounts and deleting the rows is the api package's job (api/retention.go).
package retention

import "time"

// Forever is the default: nothing is erased.
const Forever = 0

// Choices are the durations a person may pick, in days: always, 30 days,
// 90 days, a year. Fixed rather than free so the screen offers four plain
// words and nobody ends up with a 1-day retention by a typo.
var Choices = []int{Forever, 30, 90, 365}

// Valid reports whether days is one of the Choices.
func Valid(days int) bool {
	for _, c := range Choices {
		if c == days {
			return true
		}
	}
	return false
}

// Cutoff is the moment before which data goes, for a person who keeps it for
// days. ok is false for Forever (and for anything not a valid choice): then
// nothing goes.
func Cutoff(now time.Time, days int) (cutoff time.Time, ok bool) {
	if days == Forever || !Valid(days) {
		return time.Time{}, false
	}
	return now.AddDate(0, 0, -days), true
}
