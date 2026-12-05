package httpapi

import (
	"context"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
)

func thankYouID(eventID string) string {
	return messageIdentity(eventID, "campaign:thank-you")
}

func campaignHistory(ctx context.Context, repo mongostore.MessageCampaigns, e core.Event, now time.Time) ([]core.MessageCampaign, error) {
	if !core.EventClosed(e, now) {
		return repo.List(ctx, e.ID)
	}
	campaign, found, err := repo.Find(ctx, e.ID, thankYouID(e.ID))
	if !found {
		return []core.MessageCampaign{}, err
	}
	return []core.MessageCampaign{campaign}, nil
}
