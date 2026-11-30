package httpapi

import (
	"context"
	"errors"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (s *server) deliverReconfirmation(ctx context.Context, event core.Event, guest core.Guest, campaign core.MessageCampaign) string {
	revision := campaign.RSVPRevision
	if event.RSVPRevision != revision || event.RevokedGuestTokens[guest.InviteToken] {
		return "failed"
	}
	if guest.PollRevision == revision {
		return "sent"
	}
	if guest.SentAt == nil {
		if guest.SendState == "sending" {
			return "pending"
		}
		return "failed"
	}
	config := wazendFor(event.Kind)
	host, err := core.InvitationHost(event.Kind, event.Slug)
	if err != nil || guest.Phone == "" || guest.InviteToken == "" {
		return "failed"
	}
	if !inboxSendReady(config) {
		return "pending"
	}
	requestID := campaign.RequestID(guest.ID)
	content := campaign.Text + "\n\n" +
		core.InvitationMessage(campaign.InvitationCopy, "https://"+host+guestInvitationPath(guest)) +
		campaign.AdmissionCopy
	message, err := s.sendGuestText(ctx, event, guest, config, requestID, campaign.Sender, content, inboxSendOptions{linkPreview: true})
	if err != nil {
		return ""
	}
	if message.Delivery != "sent" {
		return reconfirmationOutcome(message.Delivery)
	}
	err = s.db.Collection("events").FindOne(ctx, bson.M{
		"_id": event.ID, "rsvpRevision": revision, "paymentStatus": "paid", "deletionRequested": bson.M{"$ne": true},
		"revokedGuestTokens." + guest.InviteToken: bson.M{"$ne": true},
	}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "failed"
	}
	if err != nil {
		return ""
	}
	const question = "¿Nos acompañas con los nuevos detalles?"
	payload := attendancePoll(event, guest, question)
	poll, err := s.sendGuestWhatsApp(ctx, event, guest, config, requestID+":poll", campaign.Sender, question, "/api/sendPoll", payload, inboxSendOptions{})
	if err != nil {
		return ""
	}
	if poll.Delivery != "sent" {
		return reconfirmationOutcome(poll.Delivery)
	}
	final, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	active, err := (mongostore.InvitationQueue{DB: s.db}).ActivateReconfirmationPoll(final, guest, revision, poll.ProviderID, time.Now().UTC())
	if err != nil {
		return ""
	}
	if !active {
		return "failed"
	}
	return "sent"
}

func reconfirmationOutcome(delivery string) string {
	if delivery == "sending" {
		return "uncertain"
	}
	return delivery
}
