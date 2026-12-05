package httpapi

import (
	"net/http"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (s *server) registrationInvite(r *http.Request, token string) (core.Event, core.CoupleInvite, bool) {
	if !accessTokenPattern.MatchString(token) {
		return core.Event{}, core.CoupleInvite{}, false
	}
	e, invite, err := (mongostore.Couples{DB: s.db}).Invite(r.Context(), "", hashToken(token))
	now := time.Now().UTC()
	valid := err == nil && invite.TokenHash != "" && !invite.Accepted && invite.ExpiresAt.After(now) &&
		e.PaymentStatus == "paid" && !e.IsDemo && !e.DeletionRequested && !core.EventClosed(e, now) &&
		(s.product == "" || s.product == e.Kind)
	return e, invite, valid
}

func (s *server) validRegistrationInvite(r *http.Request, token, email string) bool {
	if token == "" {
		return true
	}
	_, invite, valid := s.registrationInvite(r, token)
	return valid && invite.Email == email
}

func (s *server) enableOwnEvents(w http.ResponseWriter, r *http.Request) {
	u, err := s.user(r)
	if err != nil {
		bad(w, 401, "Sign in required")
		return
	}
	if _, err = s.db.Collection("users").UpdateOne(r.Context(), bson.M{"_id": u.ID, "sharedAccessOnly": true},
		bson.M{"$unset": bson.M{"sharedAccessOnly": ""}}); err != nil {
		bad(w, 500, "Could not enable personal events")
		return
	}
	s.me(w, r)
}
