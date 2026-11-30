package httpapi

import (
	"context"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/application"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// expireUnansweredInvitations finalizes invitations sent over 3 days ago without response,
// setting their response to not_going and releasing their capacity holds.
func (s *server) expireUnansweredInvitations(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	queue := mongostore.InvitationQueue{DB: s.db}
	guests, err := queue.InvitationsForExpiration(ctx, time.Now().UTC(), 20)
	if err != nil {
		return
	}

	app := application.Responses{
		Repository: mongostore.Responses{DB: s.db},
		Now:        func() time.Time { return time.Now().UTC() },
	}

	for _, g := range guests {
		choice, err := app.ExpireInvitation(ctx, g)
		if err != nil {
			continue
		}
		_, _ = s.db.Collection("guests").UpdateOne(ctx,
			bson.M{"_id": g.ID, "eventId": g.EventID, "sentAt": g.SentAt, "pollSentAt": g.PollSentAt, "response": "pending", "sendState": bson.M{"$ne": "removing"}},
			bson.M{"$set": bson.M{"response": choice, "responseUpdatedAt": time.Now().UTC()}},
		)
	}
}
