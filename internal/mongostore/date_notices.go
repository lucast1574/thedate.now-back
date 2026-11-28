package mongostore

import (
	"context"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s MessageCampaigns) PendingDateNotice(ctx context.Context) (core.Event, error) {
	var event core.Event
	err := s.DB.Collection("events").FindOne(ctx, bson.M{
		"dateNoticePendingAt": bson.M{"$ne": nil},
		"deletionRequested":   bson.M{"$ne": true}, "addressReleasedAt": nil,
	}, options.FindOne().SetSort(bson.D{{Key: "dateNoticePendingAt", Value: 1}})).Decode(&event)
	return event, err
}

func (s MessageCampaigns) DateNoticeRecipients(ctx context.Context, event core.Event) ([]core.CampaignRecipient, error) {
	cur, err := s.DB.Collection("guests").Find(ctx, bson.M{
		"eventId": event.ID, "sentAt": bson.M{"$ne": nil, "$lte": event.DateNoticePendingAt},
		"sendState": bson.M{"$ne": "removing"}, "phone": bson.M{"$nin": bson.A{nil, ""}},
	}, options.Find().SetProjection(bson.M{"_id": 1}))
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
