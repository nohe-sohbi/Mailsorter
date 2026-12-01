package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/protect"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Remote images are the read receipt nobody agreed to: an <img> served from the
// sender's server tells them the mail was opened, when, and from which address.
// So the reader hides them unless the person chose otherwise, and the server
// remembers one choice only: "always for this sender", per account, so it
// follows the person from one device to the next. "Afficher les images" for a
// single mail is the screen's alone and is never stored.
//
// The choice lives in sender_preferences under the sender's bare address
// (protect.NormalizeAddress: lower case, display name dropped), in its own
// showRemoteImages field. That collection is already in the account catalog, so
// export and erasure reach it with nothing more to declare.

type remoteImagesRequest struct {
	Sender  string `json:"sender"`
	Allowed bool   `json:"allowed"`
}

// SetRemoteImages records, or withdraws, "always show the images of this
// sender" for the caller.
func (h *Handler) SetRemoteImages(w http.ResponseWriter, r *http.Request) {
	userEmail := r.Header.Get("X-User-Email")
	if userEmail == "" {
		writeError(w, http.StatusUnauthorized, "User email required")
		return
	}
	var req remoteImagesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	sender := protect.NormalizeAddress(req.Sender)
	if sender == "" {
		writeError(w, http.StatusBadRequest, "Adresse d'expéditeur invalide.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	now := time.Now()
	_, err := h.db.SenderPreferences().UpdateOne(ctx,
		bson.M{"userId": userEmail, "senderEmail": sender},
		bson.M{
			"$set":         bson.M{"showRemoteImages": req.Allowed, "updatedAt": now},
			"$setOnInsert": bson.M{"createdAt": now},
		},
		options.Update().SetUpsert(true),
	)
	if err != nil {
		log.Printf("remote images: saving the choice for a sender of %s failed: %v", userEmail, err)
		writeError(w, http.StatusInternalServerError, "Le choix n'a pas pu être enregistré.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"sender": sender, "allowed": req.Allowed})
}

// remoteImagesAllowed reports whether the caller chose to always see the
// images of the sender of a mail. Anything short of a stored yes is a no,
// a datastore error included: the cost of a wrong no is one click on
// "Afficher les images", the cost of a wrong yes is a read receipt sent.
func (h *Handler) remoteImagesAllowed(ctx context.Context, userEmail, from string) bool {
	sender := protect.NormalizeAddress(from)
	if sender == "" {
		return false
	}
	err := h.db.SenderPreferences().FindOne(ctx,
		bson.M{"userId": userEmail, "senderEmail": sender, "showRemoteImages": true},
	).Err()
	if err == nil {
		return true
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		log.Printf("remote images: reading the choice of %s failed, images stay hidden: %v", userEmail, err)
	}
	return false
}
