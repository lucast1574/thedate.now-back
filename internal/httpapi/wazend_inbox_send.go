package httpapi

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (s *server) replyConversation(w http.ResponseWriter, r *http.Request) {
	e, err := s.inboxEvent(r)
	if err != nil || e.IsDemo || e.PaymentStatus != "paid" {
		bad(w, 404, "Evento no encontrado")
		return
	}
	var g core.Guest
	if s.db.Collection("guests").FindOne(r.Context(), bson.M{"_id": r.PathValue("guestId"), "eventId": e.ID, "sendState": bson.M{"$ne": "removing"}}).Decode(&g) != nil {
		bad(w, 404, "Invitado no encontrado")
		return
	}
	var in struct {
		RequestID string `json:"requestId"`
		Text      string `json:"text"`
		ReplyTo   string `json:"replyTo"`
	}
	if decode(r, &in) != nil || uuid.Validate(in.RequestID) != nil || len(strings.TrimSpace(in.Text)) == 0 || len(in.Text) > 4000 {
		bad(w, 400, "Escribe un mensaje de hasta 4000 caracteres.")
		return
	}
	config := wazendFor(e.Kind)
	if !inboxSendReady(config) {
		bad(w, 503, "WhatsApp no estÃ¡ disponible.")
		return
	}
	u, _ := s.user(r)
	replyTo := ""
	if in.ReplyTo != "" {
		original, err := (mongostore.Inbox{DB: s.db}).Message(r.Context(), in.ReplyTo)
		if err != nil || original.EventID != e.ID || original.GuestID != g.ID {
			bad(w, 400, "Mensaje original no encontrado")
			return
		}
		replyTo = original.ProviderID
	}
	message, err := s.sendGuestText(r.Context(), e, g, config, in.RequestID, u.ID, strings.TrimSpace(in.Text), inboxSendOptions{replyTo: replyTo, organizerReply: true})
	if errors.Is(err, errMessageConflict) {
		bad(w, 409, "Este envío ya está registrado con otro contenido.")
		return
	}
	if err != nil {
		bad(w, 502, "El envío requiere verificación. No lo repitas para evitar duplicados.")
		return
	}
	reply(w, 200, message)
}

var errMessageConflict = errors.New("message request reused with different content")

func inboxSendReady(config wazendSettings) bool {
	base, err := url.Parse(config.Base)
	return err == nil && base.Scheme == "https" && base.Host != "" && config.ready()
}

type inboxSendOptions struct {
	replyTo        string
	linkPreview    bool
	organizerReply bool
}

func (s *server) sendGuestText(ctx context.Context, e core.Event, g core.Guest, config wazendSettings, requestID, sender, text string, options inboxSendOptions) (core.InboxMessage, error) {
	payload := map[string]any{
		"session": config.Session, "chatId": strings.TrimPrefix(g.Phone, "+") + "@c.us",
		"text": "*" + invitationBrand(e.Kind) + " · " + core.PublishedEvent(e).Title + "*\n" + text,
	}
	if options.replyTo != "" {
		payload["reply_to"] = options.replyTo
	}
	if options.linkPreview {
		payload["linkPreview"], payload["linkPreviewHighQuality"] = true, true
	}
	return s.sendGuestWhatsApp(ctx, e, g, config, requestID, sender, text, "/api/sendText", payload, options)
}

func (s *server) sendGuestWhatsApp(ctx context.Context, e core.Event, g core.Guest, config wazendSettings, requestID, sender, text, route string, payload map[string]any, options inboxSendOptions) (core.InboxMessage, error) {
	now := time.Now().UTC()
	m := core.InboxMessage{
		ID: messageIdentity(e.ID, requestID), EventID: e.ID, GuestID: g.ID,
		Session: config.Session, Phone: g.Phone, Direction: "out", Text: text, ReplyTo: options.replyTo, OrganizerReply: options.organizerReply,
		CreatedAt: now, ReceivedAt: now, SentBy: sender, Delivery: "sending",
	}
	repo := mongostore.Inbox{DB: s.db}
	inserted, err := repo.Put(ctx, m)
	if err != nil {
		return m, err
	}
	if !inserted {
		existing, err := repo.Message(ctx, m.ID)
		if err == nil && (existing.Text != m.Text || existing.GuestID != m.GuestID) {
			return m, errMessageConflict
		}
		return existing, err
	}

	m.ProviderID, m.Delivery = postInvitationMessage(ctx, strings.TrimSuffix(config.Base, "/")+route, config.Key, payload)
	if m.Delivery == "unknown" {
		m.Delivery = "uncertain"
	}
	finish, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = s.db.Collection("inboxMessages").UpdateOne(finish, bson.M{"_id": m.ID, "delivery": "sending"}, bson.M{"$set": bson.M{"providerId": m.ProviderID, "delivery": m.Delivery}})
	return m, err
}
