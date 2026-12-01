package api

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
	"time"
)

// A history line that could not be written leaves a trace in the log, naming
// what was not recorded: the action is done by then, so it is not failed, but
// the error used to be dropped and a missing line in the history explained by
// nothing. The datastore is a dead address (newTestHandler).
func TestLogActionLogsALedgerFailure(t *testing.T) {
	h := newTestHandler(t)
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	h.logAction(ctx, "a@exemple.fr", "", "msg-1", "archive", SourceDirect)

	got := buf.String()
	want := "ledger: recording archive (direct) of message msg-1 for a@exemple.fr failed"
	if !strings.Contains(got, want) {
		t.Errorf("logAction on a dead datastore logged %q, want it to contain %q", got, want)
	}
}

// "keep" mutates nothing: no line is written, so nothing can fail.
func TestLogActionKeepWritesNothing(t *testing.T) {
	h := newTestHandler(t)
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	h.logAction(ctx, "a@exemple.fr", "", "msg-1", "keep", SourceAI)

	if got := buf.String(); got != "" {
		t.Errorf("logAction(keep) logged %q, want nothing", got)
	}
}
