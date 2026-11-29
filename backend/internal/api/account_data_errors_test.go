package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/auth"
	"github.com/nohe-sohbi/mailsorter/backend/internal/crypto"
	"github.com/nohe-sohbi/mailsorter/backend/internal/database"
	"github.com/nohe-sohbi/mailsorter/backend/internal/gmail"
	"github.com/nohe-sohbi/mailsorter/backend/internal/metrics"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// newDeadFastHandler is newTestHandler with a server-selection timeout short
// enough that a dead Mongo fails each operation in ~150 ms instead of the 30 s
// driver default, so the RGPD failure paths can be exercised over HTTP without
// waiting out every dataset.
func newDeadFastHandler(t *testing.T) *Handler {
	t.Helper()
	cli, err := mongo.Connect(context.Background(),
		options.Client().ApplyURI("mongodb://127.0.0.1:1").SetServerSelectionTimeout(150*time.Millisecond))
	if err != nil {
		t.Fatalf("connect (no dial yet): %v", err)
	}
	t.Cleanup(func() { _ = cli.Disconnect(context.Background()) })
	return &Handler{
		db:           &database.Database{Client: cli, DB: cli.Database("mailsorter")},
		gmailService: gmail.NewService("", "", ""),
		encryptor:    crypto.NewEncryptor(testSecret),
		auth:         auth.NewManager(testSecret),
		metrics:      metrics.New(),
		startedAt:    time.Now(),
	}
}

// The repro of the issue: Mongo pointed at a dead address. DELETE
// /api/account used to answer 200 {"status":"deleted"} while every
// DeleteMany had failed and the data was still there. It must now be a 500
// naming the datasets that could not be erased.
func TestDeleteAccountReportsFailureInsteadOfSuccess(t *testing.T) {
	h := newDeadFastHandler(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/account", nil)
	req.Header.Set("X-User-Email", "me@example.com")
	w := httptest.NewRecorder()

	h.DeleteAccount(w, req)

	if w.Code == http.StatusOK {
		t.Fatalf("DeleteAccount answered 200 with a dead datastore: body=%s", w.Body.String())
	}
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("DeleteAccount status = %d, want 500 (body=%s)", w.Code, w.Body.String())
	}
	var body struct {
		Status  string            `json:"status"`
		Error   string            `json:"error"`
		Errors  map[string]string `json:"errors"`
		Deleted map[string]int64  `json:"deleted"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not the JSON envelope: %v (%s)", err, w.Body.String())
	}
	if body.Status == "deleted" {
		t.Fatalf("body claims status=deleted over a failed erasure: %s", w.Body.String())
	}
	if len(body.Errors) == 0 {
		t.Fatalf("500 without an errors map: the caller cannot tell which datasets survived: %s", w.Body.String())
	}
}

// Same shape on the export side: a read failure must fail the whole export,
// never produce a complete-looking archive with datasets missing.
func TestExportAccountFailsEntirelyOnReadError(t *testing.T) {
	h := newDeadFastHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/account/export", nil)
	req.Header.Set("X-User-Email", "me@example.com")
	w := httptest.NewRecorder()

	h.ExportAccount(w, req)

	if w.Code == http.StatusOK {
		t.Fatalf("ExportAccount answered 200 with a dead datastore: %s", w.Body.String())
	}
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("ExportAccount status = %d, want 500 (body=%s)", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Disposition"); ct != "" {
		t.Fatalf("a failed export still sent Content-Disposition %q: the client would download a partial archive", ct)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if _, partial := body["exportedAt"]; partial {
		t.Fatalf("body looks like an export document despite the 500: %s", w.Body.String())
	}
}

// dumpUserRows must propagate the read error instead of returning an empty
// slice that reads as "this user has nothing here".
func TestDumpUserRowsPropagatesReadErrors(t *testing.T) {
	h := newDeadFastHandler(t)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	rows, err := h.dumpUserRows(ctx, h.db.Emails(), "me@example.com")
	if err == nil {
		t.Fatalf("dumpUserRows over a dead datastore returned nil error and %d rows: a partial export would ship silently", len(rows))
	}
}
