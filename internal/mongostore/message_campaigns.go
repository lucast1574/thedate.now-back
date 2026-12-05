package mongostore

import (
	"context"
	"errors"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type MessageCampaigns struct{ DB *mongo.Database }

func (s MessageCampaigns) collection() *mongo.Collection {
	return s.DB.Collection("messageCampaigns")
}

func (s MessageCampaigns) Find(ctx context.Context, eventID, id string) (core.MessageCampaign, bool, error) {
	var campaign core.MessageCampaign
	err := s.collection().FindOne(ctx, bson.M{"_id": id, "eventId": eventID},
		options.FindOne().SetProjection(bson.M{"recipients": 0})).Decode(&campaign)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return campaign, false, nil
	}
	return campaign, err == nil, err
}

func (s MessageCampaigns) Create(ctx context.Context, campaign core.MessageCampaign) (core.MessageCampaign, error) {
	_, err := s.collection().InsertOne(ctx, campaign)
	if mongo.IsDuplicateKeyError(err) {
		err = s.collection().FindOne(ctx, bson.M{"_id": campaign.ID, "eventId": campaign.EventID}).Decode(&campaign)
	}
	return campaign, err
}

func (s MessageCampaigns) List(ctx context.Context, eventID string) ([]core.MessageCampaign, error) {
	cur, err := s.collection().Find(ctx, bson.M{"eventId": eventID}, options.Find().
		SetProjection(bson.M{"recipients": 0}).SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(20))
	list := []core.MessageCampaign{}
	if err != nil {
		return list, err
	}
	defer cur.Close(ctx)
	return list, cur.All(ctx, &list)
}

func (s MessageCampaigns) Claim(ctx context.Context, now time.Time) (core.MessageCampaign, core.CampaignRecipient, error) {
	var campaign core.MessageCampaign
	filter := bson.M{"pending": bson.M{"$gt": 0}, "sending": 0, "recipients.state": "pending"}
	change := bson.M{
		"$set": bson.M{"recipients.$.state": "sending", "recipients.$.claimedAt": now, "lastClaimedAt": now},
		"$inc": bson.M{"pending": -1, "sending": 1},
	}
	err := s.collection().FindOneAndUpdate(ctx, filter, change,
		options.FindOneAndUpdate().SetSort(bson.D{{Key: "lastClaimedAt", Value: 1}, {Key: "createdAt", Value: 1}})).
		Decode(&campaign)
	for _, recipient := range campaign.Recipients {
		if recipient.State == "pending" {
			recipient.ClaimedAt = now
			return campaign, recipient, err
		}
	}
	return campaign, core.CampaignRecipient{}, err
}

func (s MessageCampaigns) Stale(ctx context.Context, before time.Time) (core.MessageCampaign, core.CampaignRecipient, error) {
	var campaign core.MessageCampaign
	err := s.collection().FindOne(ctx, bson.M{"sending": 1, "lastClaimedAt": bson.M{"$lt": before}}).Decode(&campaign)
	for _, recipient := range campaign.Recipients {
		if recipient.State == "sending" {
			return campaign, recipient, err
		}
	}
	return campaign, core.CampaignRecipient{}, err
}

func (s MessageCampaigns) Finish(ctx context.Context, campaignID string, recipient core.CampaignRecipient, outcome string) error {
	filter := bson.M{"_id": campaignID, "recipients": bson.M{"$elemMatch": bson.M{
		"guestId": recipient.GuestID, "state": "sending", "claimedAt": recipient.ClaimedAt,
	}}}
	_, err := s.collection().UpdateOne(ctx, filter, bson.M{
		"$set": bson.M{"recipients.$.state": outcome},
		"$inc": bson.M{"sending": -1, outcome: 1},
	})
	return err
}
