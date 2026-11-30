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

func (s *server) messageCampaignWorker(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processCampaignMessage(ctx)
		}
	}
}

func (s *server) processCampaignMessage(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 50*time.Second)
	defer cancel()
	repo := mongostore.MessageCampaigns{DB: s.db}
	now := time.Now().UTC()
	s.queueAutomaticDateNotice(ctx, repo, now)
	stale, recipient, err := repo.Stale(ctx, now.Add(-2*time.Minute))
	if err == nil && stale.RSVPRevision > 0 {
		// Both WhatsApp requests have their own durable checkpoint. Resume at the unfinished step.
		_ = repo.Finish(ctx, stale.ID, recipient, "pending")
	} else if err == nil {
		outcome := "uncertain"
		id := messageIdentity(stale.EventID, stale.RequestID(recipient.GuestID))
		m, err := (mongostore.Inbox{DB: s.db}).Message(ctx, id)
		if errors.Is(err, mongo.ErrNoDocuments) {
			// The provider is only called after the message record is inserted.
			outcome = "pending"
		} else if err == nil && (m.Delivery == "sent" || m.Delivery == "failed") {
			outcome = m.Delivery
		} else if err == nil && m.Delivery == "sending" {
			_, err = s.db.Collection("inboxMessages").UpdateOne(ctx, bson.M{"_id": id, "delivery": "sending"},
				bson.M{"$set": bson.M{"delivery": "uncertain"}})
		}
		if err == nil || errors.Is(err, mongo.ErrNoDocuments) {
			_ = repo.Finish(ctx, stale.ID, recipient, outcome)
		}
	}
	campaign, recipient, err := repo.Claim(ctx, now)
	if err != nil {
		return
	}
	outcome := s.deliverCampaignMessage(ctx, campaign, recipient.GuestID)
	if outcome != "" {
		finish, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = repo.Finish(finish, campaign.ID, recipient, outcome)
	}
}

func (s *server) deliverCampaignMessage(ctx context.Context, campaign core.MessageCampaign, guestID string) string {
	var e core.Event
	err := s.db.Collection("events").FindOne(ctx, bson.M{
		"_id": campaign.EventID, "paymentStatus": "paid", "isDemo": bson.M{"$ne": true},
		"deletionRequested": bson.M{"$ne": true}, "addressReleasedAt": nil,
	}).Decode(&e)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "failed"
	}
	if err != nil {
		return ""
	}
	includesInvitation := campaignIncludesInvitation(campaign.Kind)
	if core.EventClosed(e, time.Now()) || (includesInvitation && campaign.RSVPRevision == 0 &&
		!currentDateNotice(e, campaign.Revision, campaign.StartAt, campaign.TimeZone)) {
		return "failed"
	}
	var g core.Guest
	err = s.db.Collection("guests").FindOne(ctx, bson.M{
		"_id": guestID, "eventId": e.ID, "sendState": bson.M{"$ne": "removing"},
	}).Decode(&g)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "failed"
	}
	if err != nil {
		return ""
	}
	if campaign.RSVPRevision > 0 {
		return s.deliverReconfirmation(ctx, e, g, campaign)
	}
	config := wazendFor(e.Kind)
	if g.Phone == "" || !inboxSendReady(config) {
		return "failed"
	}
	content := campaign.Text
	if includesInvitation {
		host, err := core.InvitationHost(e.Kind, e.Slug)
		if err != nil || g.InviteToken == "" {
			return "failed"
		}
		content += "\n\nhttps://" + host + guestInvitationPath(g)
	}
	m, err := s.sendGuestText(ctx, e, g, config, campaign.RequestID(g.ID), campaign.Sender, content, inboxSendOptions{linkPreview: includesInvitation})
	if err != nil {
		return ""
	}
	if m.Delivery == "sending" {
		return "uncertain"
	}
	return m.Delivery
}
