package mongostore

import (
	"context"
	"github.com/lucast1574/thedate.now-back/internal/core"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (s Affiliates) convertReferral(ctx context.Context, buyer string, e core.Event, q core.CheckoutQuote) error {
	if !e.Payment.Live || q.PartnerID == "" || q.PartnerID == buyer {
		return nil
	}
	// Each buyer can claim a single qualifying live payment. Replays of that
	// payment may update the same credit, including after a refund.
	result, err := s.DB.Collection("users").UpdateOne(ctx, bson.M{
		"_id": buyer, "referralSponsor": q.PartnerID,
		"$or": bson.A{bson.M{"referralPayment": bson.M{"$exists": false}}, bson.M{"referralPayment": e.Payment.SessionID}},
	}, bson.M{"$set": bson.M{"referralPayment": e.Payment.SessionID}})
	if err != nil || result.MatchedCount == 0 {
		return err
	}
	return s.ConvertPartner(ctx, e, q)
}
