package httpapi

import (
	"context"
	"errors"
	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"regexp"
	"strings"
)

type messageCandidate struct {
	Server *server
	Event  core.Event
	Guest  core.Guest
}

func messageCandidates(ctx context.Context, peers []*server, m core.InboxMessage) ([]messageCandidate, error) {
	result := []messageCandidate{}
	for _, peer := range peers {
		var contacted []string
		err := peer.db.Collection("inboxMessages").Distinct(ctx, "guestId", bson.M{
			"phone": m.Phone, "session": m.Session, "direction": "out", "delivery": "sent",
		}).Decode(&contacted)
		if err != nil {
			return nil, err
		}
		contactedIDs := make(bson.A, 0, len(contacted))
		hasContact := make(map[string]bool, len(contacted))
		for _, id := range contacted {
			contactedIDs = append(contactedIDs, id)
			hasContact[id] = true
		}
		cur, err := peer.db.Collection("guests").Find(ctx, bson.M{
			"phone": m.Phone, "sendState": bson.M{"$ne": "removing"},
			"$or": bson.A{bson.M{"sentAt": bson.M{"$ne": nil}}, bson.M{"_id": bson.M{"$in": contactedIDs}}},
		})
		if err != nil {
			return nil, err
		}
		var guests []core.Guest
		err = cur.All(ctx, &guests)
		cur.Close(ctx)
		if err != nil {
			return nil, err
		}
		for _, g := range guests {
			var e core.Event
			err = peer.db.Collection("events").FindOne(ctx, bson.M{"_id": g.EventID, "isDemo": bson.M{"$ne": true}, "deletionRequested": bson.M{"$ne": true}, "paymentStatus": "paid"}).Decode(&e)
			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
					continue
				}
				return nil, err
			}
			config := wazendFor(e.Kind)
			if config.Session == m.Session && (e.PublishedAt != nil || hasContact[g.ID]) {
				result = append(result, messageCandidate{peer, e, g})
			}
		}
	}
	return result, nil
}
func candidateMatches(ctx context.Context, c messageCandidate, m core.InboxMessage) bool {
	if regexp.MustCompile(`(?i)(?:^|\W)` + core.EventMessageCode(c.Event.ID) + `(?:$|\W)`).MatchString(m.Text) {
		return true
	}
	if m.ReplyTo == "" {
		return false
	}
	if wazendMessageID(c.Guest.InvitationMessageID) == m.ReplyTo || wazendMessageID(c.Guest.InvitationTextMessageID) == m.ReplyTo {
		return true
	}
	var original core.InboxMessage
	err := c.Server.db.Collection("inboxMessages").FindOne(ctx, bson.M{"session": m.Session, "providerId": bson.M{"$in": bson.A{m.ReplyTo, "true_" + strings.TrimPrefix(m.Phone, "+") + "@c.us_" + m.ReplyTo, "false_" + strings.TrimPrefix(m.Phone, "+") + "@c.us_" + m.ReplyTo}}, "eventId": c.Event.ID, "guestId": c.Guest.ID}).Decode(&original)
	return err == nil
}
func routeIncoming(ctx context.Context, peers []*server, m core.InboxMessage, history ...bool) error {
	quiet := len(history) > 0 && history[0]
	candidates, err := messageCandidates(ctx, peers, m)
	if err != nil {
		return err
	}
	// Unknown senders never create event conversations or trigger automatic replies.
	if len(candidates) == 0 {
		return nil
	}
	for _, peer := range peers {
		old, err := (mongostore.Inbox{DB: peer.db}).Message(ctx, m.ID)
		if err == nil {
			if quiet {
				return nil
			}
			if err = peer.ensureMessageMedia(ctx, old); err != nil {
				return err
			}
			if old.EventID == "" {
				return peer.requestMessageContext(ctx, old, candidates)
			}
			for _, c := range candidates {
				if old.EventID == c.Event.ID && old.GuestID == c.Guest.ID && (old.ReplyTo != "" || strings.Contains(strings.ToUpper(old.Text), core.EventMessageCode(c.Event.ID))) {
					return resolvePendingMessage(ctx, peers[0], c, old)
				}
			}
			return nil
		}
	}
	matches := []messageCandidate{}
	for _, c := range candidates {
		if candidateMatches(ctx, c, m) {
			matches = append(matches, c)
		}
	}
	contextMessage, textMatches := contextTextReply(ctx, peers[0], m, candidates)
	if contextMessage != nil && len(matches) == 0 {
		matches = textMatches
		if len(matches) != 1 {
			m.EventID, m.GuestID = "", ""
			return peers[0].saveIncoming(ctx, &m, true)
		}
	}
	// One invitation needs no extra step, even after its public page is retired.
	if len(matches) == 0 && m.ReplyTo == "" && len(candidates) == 1 {
		matches = candidates
	}
	coordinator := peers[0]
	if len(matches) != 1 {
		if quiet {
			return nil
		}
		m.EventID, m.GuestID = "", ""
		if err = coordinator.saveIncoming(ctx, &m); err != nil {
			return err
		}
		return coordinator.requestMessageContext(ctx, m, candidates)
	}
	c := matches[0]
	m.EventID, m.GuestID = c.Event.ID, c.Guest.ID
	if err = c.Server.saveIncoming(ctx, &m, quiet); err != nil {
		return err
	}
	if quiet {
		return nil
	}
	if contextMessage != nil {
		return associatePendingMessage(ctx, coordinator, c, *contextMessage)
	}
	if m.ReplyTo != "" || strings.Contains(strings.ToUpper(m.Text), core.EventMessageCode(c.Event.ID)) {
		return resolvePendingMessage(ctx, coordinator, c, m)
	}
	return nil
}
func (s *server) saveIncoming(ctx context.Context, m *core.InboxMessage, history ...bool) error {
	repo := mongostore.Inbox{DB: s.db}
	old, err := repo.Message(ctx, m.ID)
	if err == nil {
		if old.EventID != m.EventID || old.GuestID != m.GuestID {
			return errors.New("message already associated")
		}
		return s.ensureMessageMedia(ctx, old)
	}
	if s.product == "wedding" {
		if m.Media != nil {
			m.Media.BucketKind = "wedding"
		}
	} else if m.Media != nil {
		m.Media.BucketKind = "general"
	}
	_, err = repo.Put(ctx, *m)
	if err != nil {
		return err
	}
	if len(history) > 0 && history[0] {
		return nil
	}
	return s.ensureMessageMedia(ctx, *m)
}
