package mongostore

import (
	"context"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s InvitationQueue) InvitationsForExpiration(ctx context.Context, now time.Time, limit int) ([]core.Guest, error) {
	events, err := s.DB.Collection("events").Find(ctx, bson.M{
		"paymentStatus": "paid", "publishedAt": bson.M{"$ne": nil},
		"deletionRequested": bson.M{"$ne": true},
		"$or": bson.A{
			// The exact local-midnight check below also handles timezone changes.
			bson.M{"startAt": bson.M{"$gte": now.Add(-48 * time.Hour)}},
			bson.M{"startAt": bson.M{"$in": bson.A{nil, time.Time{}}}},
			bson.M{"isDemo": true},
		},
	}, options.Find().SetProjection(bson.M{"_id": 1, "startAt": 1, "timeZone": 1, "isDemo": 1}))
	if err != nil {
		return nil, err
	}
	defer events.Close(ctx)

	var guests []core.Guest
	for len(guests) < limit && events.Next(ctx) {
		var event core.Event
		if err := events.Decode(&event); err != nil {
			return nil, err
		}
		if core.EventClosed(event, now) {
			continue
		}
		cursor, err := s.DB.Collection("guests").Find(ctx, bson.M{
			"eventId": event.ID, "response": "pending",
			"sentAt":    bson.M{"$lt": now.Add(-72 * time.Hour)},
			"sendState": bson.M{"$ne": "removing"},
		}, options.Find().SetSort(bson.D{{Key: "sentAt", Value: 1}}).SetLimit(int64(limit-len(guests))))
		if err != nil {
			return nil, err
		}
		var batch []core.Guest
		if err := cursor.All(ctx, &batch); err != nil {
			return nil, err
		}
		guests = append(guests, batch...)
	}
	return guests, events.Err()
}
