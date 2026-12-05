package core

import "time"

const ThankYouCampaign = "thank_you"

func CampaignWindowOpen(kind string, e Event, now time.Time) bool {
	if e.DeletionRequested {
		return false
	}
	if kind == ThankYouCampaign {
		return EventClosed(e, now)
	}
	return !EventClosed(e, now) && e.AddressReleasedAt == nil
}

type EventDateChange struct {
	Revision        int64     `bson:"revision" json:"revision"`
	StartAt         time.Time `bson:"startAt" json:"startAt"`
	TimeZone        string    `bson:"timeZone" json:"timeZone"`
	LocationChanged bool      `bson:"locationChanged,omitempty" json:"locationChanged,omitempty"`
	DateChanged     bool      `bson:"dateChanged,omitempty" json:"dateChanged,omitempty"`
}

type MessageCampaign struct {
	ID             string              `bson:"_id" json:"id"`
	EventID        string              `bson:"eventId" json:"-"`
	Sender         string              `bson:"sender" json:"-"`
	Text           string              `bson:"text" json:"text"`
	Kind           string              `bson:"kind" json:"kind"`
	Revision       int64               `bson:"revision,omitempty" json:"revision,omitempty"`
	RSVPRevision   int64               `bson:"rsvpRevision,omitempty" json:"-"`
	InvitationCopy string              `bson:"invitationCopy,omitempty" json:"-"`
	AdmissionCopy  string              `bson:"admissionCopy,omitempty" json:"-"`
	StartAt        time.Time           `bson:"startAt,omitempty" json:"-"`
	TimeZone       string              `bson:"timeZone,omitempty" json:"-"`
	CreatedAt      time.Time           `bson:"createdAt" json:"createdAt"`
	Pending        int                 `bson:"pending" json:"pending"`
	Sending        int                 `bson:"sending" json:"sending"`
	Sent           int                 `bson:"sent" json:"sent"`
	Failed         int                 `bson:"failed" json:"failed"`
	Uncertain      int                 `bson:"uncertain" json:"uncertain"`
	Recipients     []CampaignRecipient `bson:"recipients" json:"-"`
}

type CampaignRecipient struct {
	GuestID   string    `bson:"guestId"`
	State     string    `bson:"state"`
	ClaimedAt time.Time `bson:"claimedAt,omitempty"`
}

func (c MessageCampaign) RequestID(guestID string) string {
	return "campaign:" + c.ID + ":" + guestID
}
