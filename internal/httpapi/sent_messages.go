package httpapi

import (
	"net/http"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (s *server) sentMessages(w http.ResponseWriter, r *http.Request) {
	e, err := s.planningEvent(r)
	if err != nil || e.IsDemo || e.PaymentStatus != "paid" || !core.EventClosed(e, time.Now()) {
		bad(w, 404, "Evento no encontrado")
		return
	}
	ctx := r.Context()
	var guest core.Guest
	err = s.db.Collection("guests").FindOne(ctx, bson.M{"_id": r.PathValue("guestId"), "eventId": e.ID}).Decode(&guest)
	if err != nil {
		bad(w, 404, "Invitado no encontrado")
		return
	}
	messages, err := (mongostore.Inbox{DB: s.db}).SentMessages(ctx, e.ID, guest.ID, r.URL.Query().Get("before"))
	if err != nil {
		bad(w, 400, "No pudimos cargar esta conversación.")
		return
	}
	hasMore := len(messages) == mongostore.InboxPageSize
	if !hasMore {
		messages = append(messages, initialInvitationMessages(core.WithResponse(e, guest))...)
	}
	reply(w, 200, map[string]any{"messages": messages, "hasMore": hasMore})
}
