package httpapi

import (
	"context"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
)

func (s *server) queueAutomaticDateNotice(ctx context.Context, repo mongostore.MessageCampaigns, now time.Time) {
	event, err := repo.PendingDateNotice(ctx)
	if err != nil {
		return
	}
	if event.IsDemo || event.PaymentStatus != "paid" || event.PublishedAt == nil ||
		event.DateChange == nil || core.EventClosed(event, now) {
		_ = repo.CompleteDateNotice(ctx, event)
		return
	}
	if event.RSVPRevision == 0 && !inboxSendReady(wazendFor(event.Kind)) {
		return
	}
	revision := event.DateChange.Revision
	id := dateNoticeID(event, revision)
	_, found, err := repo.Find(ctx, event.ID, id)
	if err != nil {
		return
	}
	if !found {
		recipients, err := repo.DateNoticeRecipients(ctx, event)
		if err != nil {
			return
		}
		if len(recipients) > 0 {
			campaign := core.MessageCampaign{
				ID: id, EventID: event.ID, Text: dateNoticeText(event), Kind: "date_change",
				Revision: revision, RSVPRevision: event.RSVPRevision, StartAt: event.StartAt, TimeZone: event.TimeZone,
				InvitationCopy: event.InvitationMessage, AdmissionCopy: invitationAdmissionText(event),
				CreatedAt: *event.DateNoticePendingAt, Pending: len(recipients), Recipients: recipients,
			}
			if _, err = repo.Create(ctx, campaign); err != nil {
				return
			}
		}
	}
	_ = repo.CompleteDateNotice(ctx, event)
}
