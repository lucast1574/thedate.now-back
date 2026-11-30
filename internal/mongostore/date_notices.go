package mongostore

import (
	"context"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s InvitationQueue) ActivateReconfirmationPoll(ctx context.Context, guest core.Guest, revision int64, providerID string, now time.Time) (bool, error) {
	fields := bson.M{"pollRevision": revision, "invitationMessageId": providerID, "pollSentAt": now, "response": "pending"}
	if guest.InitialInvitationPollID == "" && guest.PollSentAt == nil && guest.InvitationMessageID != "" {
		fields["initialInvitationPollId"] = guest.InvitationMessageID
	}
	result, err := s.DB.Collection("guests").UpdateOne(ctx, bson.M{
		"_id": guest.ID, "eventId": guest.EventID, "inviteToken": guest.InviteToken,
		"sendState": bson.M{"$ne": "removing"},
		"$or":       bson.A{bson.M{"pollRevision": nil}, bson.M{"pollRevision": bson.M{"$lt": revision}}},
	}, bson.M{"$set": fields})
	return err == nil && result.MatchedCount == 1, err
}

func (s MessageCampaigns) PendingDateNotice(ctx context.Context) (core.Event, error) {
	var event core.Event
	err := s.DB.Collection("events").FindOne(ctx, bson.M{
		"dateNoticePendingAt": bson.M{"$ne": nil},
		"deletionRequested":   bson.M{"$ne": true}, "addressReleasedAt": nil,
	}, options.FindOne().SetSort(bson.D{{Key: "dateNoticePendingAt", Value: 1}})).Decode(&event)
	return event, err
}

func (s MessageCampaigns) DateNoticeRecipients(ctx context.Context, event core.Event) ([]core.CampaignRecipient, error) {
	sent := bson.M{"sentAt": bson.M{"$ne": nil, "$lte": event.DateNoticePendingAt}}
	filter := bson.M{
		"eventId":   event.ID,
		"sendState": bson.M{"$ne": "removing"}, "phone": bson.M{"$nin": bson.A{nil, ""}},
	}
	if event.RSVPRevision > 0 {
		filter["$or"] = bson.A{sent, bson.M{
			"sendStartedAt": bson.M{"$lte": event.DateNoticePendingAt},
			"$or":           bson.A{bson.M{"sentAt": bson.M{"$ne": nil}}, bson.M{"sendState": "sending"}},
		}}
	} else {
		filter["sentAt"] = sent["sentAt"]
	}
	cur, err := s.DB.Collection("guests").Find(ctx, filter, options.Find().SetProjection(bson.M{"_id": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var recipients []core.CampaignRecipient
	for cur.Next(ctx) {
		var guest core.Guest
		if err = cur.Decode(&guest); err != nil {
			return nil, err
		}
		recipients = append(recipients, core.CampaignRecipient{GuestID: guest.ID, State: "pending"})
	}
	return recipients, cur.Err()
}

func (s MessageCampaigns) CompleteDateNotice(ctx context.Context, event core.Event) error {
	filter := bson.M{"_id": event.ID, "dateNoticePendingAt": event.DateNoticePendingAt}
	if event.DateChange != nil {
		filter["dateChange.revision"] = event.DateChange.Revision
	}
	_, err := s.DB.Collection("events").UpdateOne(ctx, filter, bson.M{"$unset": bson.M{"dateNoticePendingAt": ""}})
	return err
}
