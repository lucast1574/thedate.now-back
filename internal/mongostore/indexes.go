package mongostore

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if err := EnsureInboxIndexes(ctx, db); err != nil {
		return err
	}
	_, err := db.Collection("users").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true)})
	if err != nil {
		return err
	}
	_, err = db.Collection("users").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "googleSub", Value: 1}}, Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"googleSub": bson.M{"$exists": true}})})
	if err != nil {
		return err
	}
	if err = EnsurePaidAddressIndex(ctx, db); err != nil {
		return err
	}
	_, err = db.Collection("guests").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "inviteToken", Value: 1}}, Options: options.Index().SetUnique(true)})
	if err != nil {
		return err
	}
	_, err = db.Collection("users").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "affiliateCode", Value: 1}}, Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"affiliateCode": bson.M{"$exists": true}})})
	if err != nil {
		return err
	}
	for collection, indexes := range map[string][]mongo.IndexModel{
		"messageCampaigns": {{Keys: bson.D{{Key: "eventId", Value: 1}, {Key: "createdAt", Value: -1}}}, {Keys: bson.D{{Key: "sending", Value: 1}, {Key: "lastClaimedAt", Value: 1}, {Key: "pending", Value: 1}}}},
		"supportTickets":   {{Keys: bson.D{{Key: "requesterId", Value: 1}, {Key: "requestId", Value: 1}}, Options: options.Index().SetUnique(true)}, {Keys: bson.D{{Key: "requesterId", Value: 1}, {Key: "createdAt", Value: -1}}}, {Keys: bson.D{{Key: "state", Value: 1}, {Key: "createdAt", Value: -1}}}},
		"events":           {{Keys: bson.D{{Key: "ownerId", Value: 1}}}, {Keys: bson.D{{Key: "coupleUserIds", Value: 1}}}, {Keys: bson.D{{Key: "invitationsEnabled", Value: 1}, {Key: "invitationCheckedAt", Value: 1}}}, {Keys: bson.D{{Key: "dateNoticePendingAt", Value: 1}}, Options: options.Index().SetSparse(true)}},
		"guests":           {{Keys: bson.D{{Key: "eventId", Value: 1}, {Key: "sentAt", Value: 1}}}, {Keys: bson.D{{Key: "invitationMessageId", Value: 1}}}, {Keys: bson.D{{Key: "eventId", Value: 1}, {Key: "queuePosition", Value: 1}, {Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}}},
		"coupleInvites":    {{Keys: bson.D{{Key: "tokenHash", Value: 1}}, Options: options.Index().SetUnique(true)}},
		"deployments":      {{Keys: bson.D{{Key: "phase", Value: 1}, {Key: "finalized", Value: 1}, {Key: "nextAttemptAt", Value: 1}, {Key: "leaseUntil", Value: 1}}}},
		"rateLimits":       {{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)}},
	} {
		if _, err = db.Collection(collection).Indexes().CreateMany(ctx, indexes); err != nil {
			return err
		}
	}
	if err = EnsureMobileIndexes(ctx, db); err != nil {
		return err
	}
	return EnsureEmailIndexes(ctx, db)
}
