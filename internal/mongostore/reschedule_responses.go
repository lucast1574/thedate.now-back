package mongostore

import (
	"context"
	"maps"
	"strings"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s Responses) resetInvitedResponses(ctx context.Context, event core.Event, set bson.M, now time.Time) error {
	cursor, err := s.DB.Collection("guests").Find(ctx, bson.M{
		"eventId": event.ID, "sendState": bson.M{"$ne": "removing"},
		"$or": bson.A{bson.M{"sentAt": bson.M{"$ne": nil}}, bson.M{"sendState": "sending"}},
	}, options.Find().SetProjection(bson.M{"_id": 1}))
	if err != nil {
		return err
	}
	var invited []core.Guest
	if err := cursor.All(ctx, &invited); err != nil {
		return err
	}
	if len(invited) == 0 {
		return nil
	}
	responses := maps.Clone(event.Responses)
	if responses == nil {
		responses = make(map[string]core.Response, len(invited))
	}
	holds := maps.Clone(event.InvitationHolds)
	if holds == nil {
		holds = map[string]int{}
	}
	reset := make(map[string]bool, len(invited))
	for _, guest := range invited {
		reset[guest.ID] = true
		old := event.Responses[guest.ID]
		responses[guest.ID] = core.Response{Choice: "pending"}
		if old.Active(now) && old.Seats > event.InvitationHolds[guest.ID] {
			holds[guest.ID] = old.Seats
		}
	}
	set["responses"] = responses
	if len(holds) > 0 {
		set["invitationHolds"] = holds
	}
	if event.ResponseReceipts == nil {
		set["responseReceipts"] = bson.M{}
	}
	if event.Seating != nil {
		plan := *event.Seating
		plan.Assignments = maps.Clone(plan.Assignments)
		maps.DeleteFunc(plan.Assignments, func(member, _ string) bool {
			id, _, _ := strings.Cut(member, "~")
			return reset[id]
		})
		if len(plan.Assignments) != len(event.Seating.Assignments) {
			plan.Version++
			set["seating"] = plan
		}
	}
	return nil
}
