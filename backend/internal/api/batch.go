package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/gmail"
	"github.com/nohe-sohbi/mailsorter/backend/internal/imap"
	"github.com/nohe-sohbi/mailsorter/backend/internal/mailbox"
	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
	"github.com/nohe-sohbi/mailsorter/backend/internal/protect"
	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	gmailapi "google.golang.org/api/gmail/v1"
)

// maxBatchActionSize bounds one batch so a crafted request can't make the server
// hold a Gmail connection open for thousands of sequential mutations. The inbox
// page tops out at 100 messages, so this covers "select all" with room to spare.
const maxBatchActionSize = 200

// BatchActionRequest is the body of POST /api/emails/batch-action.
type BatchActionRequest struct {
	MessageIDs []string `json:"messageIds"`
	Action     string   `json:"action"`
	LabelName  string   `json:"labelName,omitempty"`
}

// batchActionResult reports one message's outcome so the client can tell the
// difference between "done", "shielded by your protected list" and "failed".
type batchActionResult struct {
	Applied []string `json:"applied"`
	// AlreadyOut is the messages that had already left the inbox (moved by
	// Mailsorter before, or by another mail client): nothing was done to
	// them, they are neither applied nor failed, and the screen takes them
	// off the list all the same.
	AlreadyOut  []string `json:"alreadyOut"`
	Failed      int      `json:"failed"`
	Protected   int      `json:"protectedSkipped"`
	Total       int      `json:"total"`
	LabelName   string   `json:"labelName,omitempty"`
	Reversible  bool     `json:"reversible"`
	InverseName string   `json:"inverse,omitempty"`
	// Message says why some were not done, when the user can act on it (a
	// folder Mailsorter does not file into, see filingRefusal).
	Message string `json:"message,omitempty"`
}

// batchInverse maps a batch action to the action that undoes it.
//
// Un-labelling needs a Gmail label id, which the client does not have. It has
// the label NAME though (it is what it sent to apply it), and the server can
// resolve one to the other, so labelling is reversible after all: this is the
// bulk action a user is most likely to regret, since it is the only one that
// leaves no visible trace in the inbox to undo by hand.
//
// Marking as read stays one-way on purpose: "unread" is rarely what the user
// means by undoing a triage pass.
var batchInverse = map[string]string{
	"archive": "unarchive",
	"delete":  "untrash",
	"label":   "unlabel",
}

// BatchAction applies one triage action to a list of messages in a single
// request, over whichever transport the mailbox uses. Selecting emails in the
// inbox used to only scope AI analysis: there was no way to archive, trash,
// label or mark the selection as read without going through the model. This
// is the deterministic, quota-free path. Over IMAP a label is a folder:
// "label" files the selection there ("Classer"), the name settled once
// (FilingName), the folder made if missing, the whole selection in one move
// (MoveOutMany), a special folder refused with 422 (filingRefusal).
//
// Protected senders are shielded from destructive actions exactly as they are
// in the bulk-by-sender and rules paths, and over IMAP from filing too
// (allowsOn); non-destructive actions still run on them. Failures are counted rather than aborting the batch, so one bad message
// never costs the user the other 99.
func (h *Handler) BatchAction(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	var req BatchActionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.MessageIDs) == 0 {
		writeError(w, http.StatusBadRequest, "Aucun email sélectionné")
		return
	}
	if len(req.MessageIDs) > maxBatchActionSize {
		writeError(w, http.StatusBadRequest, "Trop d'emails sélectionnés en une fois")
		return
	}
	switch req.Action {
	case "archive", "delete", "read", "unread", "star", "unstar":
	case "label":
		if req.LabelName == "" {
			writeError(w, http.StatusBadRequest, "Nom du libellé requis")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "Action non supportée")
		return
	}

	// Mutations are sequential and network-bound; budget generously but stay
	// under any sane proxy timeout.
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	session, err := h.openSession(ctx, userEmail)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	defer session.Close()
	imapBox := session.Transport == provider.TransportIMAP

	var labelID string
	if req.Action == "label" && imapBox {
		// Over IMAP a label is the folder of that name: settled once for the
		// whole selection, as the AI's proposal is (FilingName: one of the
		// user's folders named alike, or the name a new one gets), and made
		// when the selection moves. A special folder, or a name no folder is
		// made under, is refused before anything moves.
		labelID, err = session.imapc.FilingName(req.LabelName)
		if why, ok := filingRefusal(err); ok {
			writeError(w, http.StatusUnprocessableEntity, why)
			return
		}
		if err != nil {
			writeError(w, http.StatusBadGateway, "Classement impossible : "+err.Error())
			return
		}
	} else if req.Action == "label" {
		labelID, err = h.ensureLabel(ctx, session.gmail, userEmail, req.LabelName)
		if err != nil {
			writeError(w, http.StatusBadGateway, "Création du libellé impossible : "+err.Error())
			return
		}
	}

	// One lookup for the whole batch: the protected check needs each sender, and
	// the ledger needs the subject/sender to say which email was acted on.
	//
	// Over the Gmail API the list the user selects from is served live from
	// Gmail, while the local mailbox is only written by syncInbox, so a message
	// can perfectly well be on screen and absent here. That gap used to
	// silently defeat the protected-sender shield: an unknown sender reads as
	// "not protected", and a VIP's mail would be trashed by a bulk action the
	// moment a sync had not run (or had failed, which the client swallows).
	// Anything still missing is resolved straight from Gmail below. Over IMAP
	// the list IS the stored copy, and there is no one to ask (identityIn):
	// a message it does not hold stays unknown, which the shield refuses below.
	identities := h.emailIdentities(ctx, userEmail, session.generation(), req.MessageIDs)
	// Over IMAP filing a mail takes it out of the inbox, as archiving does:
	// the shield reads it as destructive there (allowsOn).
	destructive := protect.IsDestructive(req.Action)
	if imapBox {
		destructive = protect.IsDestructiveOnFolders(req.Action)
	}
	// The protected list only for what takes mail out of the inbox: read,
	// unread, a star or a Gmail label do not depend on it, and do not wait
	// on it.
	var protectedList protect.Shield
	if destructive {
		if protectedList, err = h.protectedValues(ctx, userEmail); err != nil {
			writeProtectedUnreadable(w, userEmail, err)
			return
		}
	}
	if !imapBox && (!protectedList.Empty() || len(identities) < len(req.MessageIDs)) {
		h.fillMissingIdentities(ctx, session.gmail, req.MessageIDs, identities)
	}

	res := batchActionResult{
		Applied:     make([]string, 0, len(req.MessageIDs)),
		AlreadyOut:  []string{},
		Total:       len(req.MessageIDs),
		LabelName:   req.LabelName,
		InverseName: batchInverse[req.Action],
	}
	if req.Action == "label" && imapBox {
		// The folder it went into, which can differ from the name typed
		// ("Facture" into "Factures"): the screen says this one.
		res.LabelName = labelID
	}
	res.Reversible = res.InverseName != "" && batchUndoReaches(session.Transport)

	// The messages the action may touch, in the order they were sent.
	eligible := make([]string, 0, len(req.MessageIDs))
	for _, id := range req.MessageIDs {
		if id == "" {
			res.Failed++
			continue
		}
		meta := identities[id]
		// Fail safe. A destructive action on a message whose sender could not be
		// established is refused rather than assumed harmless: the whole point of
		// the protected list is that it cannot be bypassed by a missing lookup.
		if destructive && !protectedList.Empty() && meta.From == "" {
			res.Protected++
			continue
		}
		if !allowsOn(session.Transport, req.Action, meta.From, protectedList) {
			res.Protected++
			continue
		}
		eligible = append(eligible, id)
	}

	filed := ""
	if req.Action == "label" {
		filed = res.LabelName
	}
	done := func(id string) {
		meta := identities[id]
		res.Applied = append(res.Applied, id)
		h.logActionFiled(ctx, userEmail, session.generation(), id, req.Action, SourceDirect, meta.Subject, meta.From, filed)
	}
	failed := func(id string, err error) {
		log.Printf("batch-action: %s on message %s of %s: %v", req.Action, id, userEmail, err)
		res.Failed++
		if why, ok := filingRefusal(err); ok && res.Message == "" {
			res.Message = why
		}
	}

	mb := session.Mailbox()
	if imapMove, mut := movesOutOfIMAPInbox(mb, req.Action, labelID); imapMove != nil {
		// Archiving, deleting or filing a selection over IMAP: one UID MOVE
		// for the whole of it, not one search and one move per message.
		outcome := imapMove.MoveOutMany(ctx, eligible, mut)
		moved := make(map[string]bool, len(outcome.Moved))
		for _, id := range outcome.Moved {
			moved[id] = true
		}
		out := make(map[string]bool, len(outcome.Out))
		for _, id := range outcome.Out {
			out[id] = true
		}
		for _, id := range eligible {
			switch {
			case moved[id]:
				done(id)
			case out[id]:
				res.AlreadyOut = append(res.AlreadyOut, id)
			default:
				failed(id, outcome.Failed[id])
			}
		}
		writeJSON(w, http.StatusOK, res)
		return
	}

	for _, id := range eligible {
		// The deadline is not plumbed into the Gmail client, so the loop has to
		// check it itself: past it, every ledger write would fail silently and
		// the batch would keep mutating the mailbox off the books. Since the
		// context descends from the request, this also stops the batch when the
		// caller hangs up, rather than mutating an inbox nobody is waiting on.
		if ctx.Err() != nil {
			res.Failed++
			continue
		}
		applyErr := h.applyVerb(ctx, mb, session.RefFor(ctx, id), req.Action, labelID)
		switch {
		case errors.Is(applyErr, errAlreadyOut), errors.Is(applyErr, errLeftInbox):
			// It had already left the inbox (a screen left open, another mail
			// client): nothing happened, so it is neither done nor failed, and
			// "Annuler" must not send it back.
			res.AlreadyOut = append(res.AlreadyOut, id)
		case applyErr != nil:
			failed(id, applyErr)
		default:
			done(id)
		}
	}

	writeJSON(w, http.StatusOK, res)
}

// movesOutOfIMAPInbox is the IMAP mailbox and the mutation when verb moves a
// message out of an IMAP inbox (archive, delete, or label, which files into
// the folder named labelID): the batch then moves the whole selection at
// once. nil on the Gmail API, and for a flag.
func movesOutOfIMAPInbox(mb mailbox.Mailbox, verb, labelID string) (*mirroredIMAP, mailbox.Mutation) {
	box, ok := mb.(mirroredIMAP)
	if !ok {
		return nil, mailbox.Mutation{}
	}
	action, err := mailbox.Parse(verb)
	if err != nil {
		return nil, mailbox.Mutation{}
	}
	mut := mailbox.Mutation{Action: action, LabelID: labelID}
	op, err := mailbox.IMAPOpFor(mut)
	if err != nil || op.Kind != mailbox.IMAPMove || op.To == mailbox.FolderInbox {
		return nil, mailbox.Mutation{}
	}
	return &box, mut
}

// batchUndoReaches reports whether BatchUndo can reverse a batch for a mailbox
// on this transport: the Gmail API, and IMAP since a moved message remembers
// where it went (mirroredIMAP). Every path that applies a batch reports it
// from here (BatchAction and apply-batch do). Kept next
// to BatchUndo so that porting it to a session changes the answer in the same
// diff: an "Annuler" that answers 501 is worse than no button.
func batchUndoReaches(transport provider.Transport) bool {
	return transport == provider.TransportGmailAPI || transport == provider.TransportIMAP
}

// BatchUndo reverses a batch that was just applied. It is deliberately separate
// from the per-entry history undo: the client holds the exact ids it changed, so
// undoing costs one request instead of N ledger round-trips, which is what makes
// a real "Annuler" affordance on a 100-email action possible.
func (h *Handler) BatchUndo(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}

	var req BatchActionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	inverse, ok := batchInverse[req.Action]
	if !ok {
		writeError(w, http.StatusBadRequest, "Cette action n'est pas réversible")
		return
	}
	if len(req.MessageIDs) == 0 {
		writeError(w, http.StatusBadRequest, "Aucun email à restaurer")
		return
	}
	if len(req.MessageIDs) > maxBatchActionSize {
		writeError(w, http.StatusBadRequest, "Trop d'emails à restaurer en une fois")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	if transport, _, err := h.transportFor(ctx, userEmail); err == nil && transport == provider.TransportIMAP {
		// Over IMAP a filed mail comes back from the folder Mailsorter
		// recorded, like an archived one: no label name is needed.
		h.batchUndoIMAP(ctx, w, userEmail, req, inverse)
		return
	}
	// Un-labelling a Gmail message is the one reversal that takes an
	// argument: which label to take off.
	if inverse == "unlabel" && req.LabelName == "" {
		writeError(w, http.StatusBadRequest, "Nom du libellé requis")
		return
	}

	gmailClient, err := h.gmailClientFor(ctx, userEmail)
	if err != nil {
		writeAuthError(w, err)
		return
	}

	// The label id is resolved once for the whole batch, from the name the
	// caller applied.
	var labelID string
	if inverse == "unlabel" {
		labelID, err = h.ensureLabel(ctx, gmailClient, userEmail, req.LabelName)
		if err != nil {
			writeError(w, http.StatusBadGateway, "Libellé introuvable : "+err.Error())
			return
		}
	}

	restored := 0
	for _, id := range req.MessageIDs {
		if id == "" {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		if err := h.applyInverseActionWithLabel(gmailClient, userEmail, id, inverse, labelID); err != nil {
			continue
		}
		restored++
		h.recordUndo(ctx, userEmail, "", id, req.Action, inverse)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"restored": restored, "total": len(req.MessageIDs)})
}

// batchUndoIMAP is BatchUndo on an IMAP mailbox: each message is fetched back
// from where Mailsorter moved it (mirroredIMAP), by the number it had in the
// inbox, which is the number the client holds. Taking a label off is the same
// return, from the folder the mail was filed in. One that is no longer there
// is not restored and not counted.
func (h *Handler) batchUndoIMAP(ctx context.Context, w http.ResponseWriter, userEmail string, req BatchActionRequest, inverse string) {
	session, err := h.openSession(ctx, userEmail)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	defer session.Close()

	gen := session.generation()
	restored, gone, copies := 0, 0, 0
	for _, id := range req.MessageIDs {
		if id == "" {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		if h.ofOtherGeneration(ctx, userEmail, gen, id, req.Action) {
			// The action was on a mailbox no longer connected: this number
			// names a mail of the one connected now.
			gone++
			continue
		}
		if err := h.applyVerb(ctx, session.Mailbox(), session.RefFor(ctx, id), inverse, ""); err != nil {
			if errors.Is(err, errAlreadyBack) {
				// Another "Annuler" brought it back a moment ago and recorded it.
				restored++
				continue
			}
			if errors.Is(err, errNotWhereLeft) || errors.Is(err, errUndoExpired) {
				gone++
			} else if errors.Is(err, imap.ErrAmbiguous) {
				copies++
			} else {
				log.Printf("batch-undo: message %s of %s not put back: %v", id, userEmail, err)
			}
			continue
		}
		restored++
		h.recordUndo(ctx, userEmail, gen, id, req.Action, inverse)
	}
	answer := map[string]interface{}{"restored": restored, "total": len(req.MessageIDs)}
	// The others came back; say why these did not, rather than let the
	// screen announce a full undo.
	var why []string
	if gone > 0 {
		why = append(why, notWhereLeftMessage)
		answer["notWhereLeft"] = gone
	}
	if copies > 0 {
		why = append(why, severalCopiesMessage)
		answer["severalCopies"] = copies
	}
	if len(why) > 0 {
		answer["message"] = strings.Join(why, " ")
	}
	writeJSON(w, http.StatusOK, answer)
}

// ofOtherGeneration says whether the latest entry of this action on this
// message, not undone, is of another mailbox than the one connected now (gen):
// final, see ofCurrentGeneration. A store that cannot answer is logged, and
// the entry taken as another's: acting on the wrong mail is worse than not
// bringing one back.
func (h *Handler) ofOtherGeneration(ctx context.Context, userEmail, gen, messageID, action string) bool {
	var entry models.ActionLog
	err := h.db.ActionLog().FindOne(ctx,
		bson.M{"userId": userEmail, "messageId": messageID, "action": action, "undone": bson.M{"$ne": true}},
		options.FindOne().SetSort(bson.M{"createdAt": -1}).SetProjection(bson.M{"generation": 1}),
	).Decode(&entry)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false
	}
	if err != nil {
		log.Printf("batch-undo: read the entry of message %s of %s: %v", messageID, userEmail, err)
		return true
	}
	return !ofCurrentGeneration(entry, gen)
}

// recordUndo marks the forward entry undone, so the history does not
// offer a second "Annuler" on work already reversed, and records the reversal
// itself. Deliberately the MOST RECENT matching entry only: an UpdateMany here
// would stamp every past archive of the same message as undone, rewriting
// history the user never touched. Without the reversal entry a batch undo left
// no trace and the ledger stopped being a truthful account of what Mailsorter
// did. Of the mailbox connected now (gen): an entry of another names another
// mail.
func (h *Handler) recordUndo(ctx context.Context, userEmail, gen, id, action, inverse string) {
	var entry models.ActionLog
	err := h.db.ActionLog().FindOneAndUpdate(ctx,
		bson.M{"userId": userEmail, "generation": inGeneration(gen), "messageId": id, "action": action, "undone": bson.M{"$ne": true}},
		bson.M{"$set": bson.M{"undone": true, "undoneAt": time.Now()}},
		options.FindOneAndUpdate().SetSort(bson.M{"createdAt": -1}),
	).Decode(&entry)
	if err == nil {
		h.logActionFiled(ctx, userEmail, gen, id, inverse, SourceUndo, entry.Subject, entry.From, entry.LabelName)
	} else {
		h.logAction(ctx, userEmail, gen, id, inverse, SourceUndo)
	}
}

// emailIdentities resolves the subject/sender of a set of messages in one
// indexed query. Messages absent from the local mailbox simply yield a zero
// value; callers that need certainty must fill the gaps (see
// fillMissingIdentities).
//
// The projection matters: without it this pulls every message body in the batch
// out of Mongo to read two header fields. gen is the mailbox the ids are of
// (see generation.go), "" over the Gmail API.
func (h *Handler) emailIdentities(ctx context.Context, userEmail, gen string, messageIDs []string) map[string]models.Email {
	out := make(map[string]models.Email, len(messageIDs))
	if len(messageIDs) == 0 {
		return out
	}
	cursor, err := h.db.Emails().Find(ctx, bson.M{
		"userId":     userEmail,
		"generation": inGeneration(gen),
		"messageId":  bson.M{"$in": messageIDs},
	}, options.Find().SetProjection(bson.M{"messageId": 1, "subject": 1, "from": 1, "threadId": 1}))
	if err != nil {
		return out
	}
	defer cursor.Close(ctx)

	var rows []models.Email
	if err := cursor.All(ctx, &rows); err != nil {
		return out
	}
	for _, e := range rows {
		out[e.MessageID] = e
	}
	return out
}

// suggestionEmailIDs maps a set of suggestion ids to the message ids they act
// on, in one query, so a batch can pre-resolve identities without a per-item
// round trip. Unparseable or foreign ids are skipped; the caller's loop reports
// them as failures on its own.
func (h *Handler) suggestionEmailIDs(ctx context.Context, userEmail string, suggestionIDs []string) []string {
	oids := make([]primitive.ObjectID, 0, len(suggestionIDs))
	for _, id := range suggestionIDs {
		if oid, err := primitive.ObjectIDFromHex(id); err == nil {
			oids = append(oids, oid)
		}
	}
	if len(oids) == 0 {
		return nil
	}
	cursor, err := h.db.AISuggestions().Find(ctx,
		bson.M{"_id": bson.M{"$in": oids}, "userId": userEmail},
		options.Find().SetProjection(bson.M{"emailId": 1}))
	if err != nil {
		return nil
	}
	defer cursor.Close(ctx)

	var rows []models.AISuggestion
	if err := cursor.All(ctx, &rows); err != nil {
		return nil
	}
	out := make([]string, 0, len(rows))
	for _, s := range rows {
		if s.EmailID != "" {
			out = append(out, s.EmailID)
		}
	}
	return out
}

// emailIdentity resolves one message's sender and subject: local mailbox first,
// Gmail headers as a fallback. Used by the single-message triage paths so their
// ledger entries carry an identity at WRITE time, which is what makes them
// searchable, since the read-time resolution happens after the query has run.
func (h *Handler) emailIdentity(ctx context.Context, gmailClient *gmailapi.Service, userEmail, messageID string) models.Email {
	found := h.emailIdentities(ctx, userEmail, "", []string{messageID})
	if e, ok := found[messageID]; ok && (e.From != "" || e.Subject != "") {
		return e
	}
	h.fillMissingIdentities(ctx, gmailClient, []string{messageID}, found)
	return found[messageID]
}

// fillMissingIdentities asks Gmail for the sender/subject of the messages the
// local mailbox does not know about, mutating the map in place. Headers only, so
// the cost is one small call per unknown message and nothing for the rest.
//
// A message whose metadata cannot be fetched is left absent on purpose: the
// caller must be able to tell "sender unknown" from "sender is nobody", because
// that distinction is what keeps the protected-sender shield honest.
func (h *Handler) fillMissingIdentities(ctx context.Context, gmailClient *gmailapi.Service, messageIDs []string, into map[string]models.Email) {
	for _, id := range messageIDs {
		if id == "" {
			continue
		}
		if e, ok := into[id]; ok && (e.From != "" || e.Subject != "") {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		msg, err := h.gmailService.GetMessageMetadata(gmailClient, id)
		if err != nil {
			continue
		}
		from, subject, _, _ := gmail.ParseEmailHeaders(msg)
		into[id] = models.Email{MessageID: id, From: from, Subject: subject, ThreadID: msg.ThreadId}
	}
}
