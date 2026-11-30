package mongostore

import (
	"context"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func invitationHistoryScope(guest core.Guest) bson.M {
	return bson.M{"_id": guest.ID, "eventId": guest.EventID, "phone": guest.Phone, "sentAt": guest.SentAt}
}

func (s Inbox) ClaimInvitationRecovery(ctx context.Context, guest core.Guest, now time.Time) (bool, error) {
	filter := invitationHistoryScope(guest)
	filter["$or"] = bson.A{
		bson.M{"initialInvitationCheckedAt": nil},
		bson.M{"initialInvitationCheckedAt": bson.M{"$lt": now.Add(-time.Hour)}},
	}
	result, err := s.DB.Collection("guests").UpdateOne(ctx, filter, bson.M{"$set": bson.M{"initialInvitationCheckedAt": now}})
	return err == nil && result.MatchedCount == 1, err
}

func (s Inbox) SaveRecoveredInvitation(ctx context.Context, guest core.Guest, text, poll *core.InvitationMessageSnapshot) {
	// Only fill missing history. The delivery worker may have saved the exact payload concurrently.
	for field, snapshot := range map[string]*core.InvitationMessageSnapshot{"initialInvitationText": text, "initialInvitationPoll": poll} {
		if snapshot != nil {
			filter := invitationHistoryScope(guest)
			filter[field] = nil
			_, _ = s.DB.Collection("guests").UpdateOne(ctx, filter, bson.M{"$set": bson.M{field: snapshot}})
		}
	}
}
