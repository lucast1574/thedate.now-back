package core

import "time"

const PartnerHold = 7 * 24 * time.Hour

type CheckoutQuote struct {
	Amount    int64  `bson:"amount" json:"amount"`
	PartnerID string `bson:"partnerId,omitempty" json:"partnerId,omitempty"`
	Benefit   int64  `bson:"benefit" json:"benefit"`
	Mode      string `bson:"mode" json:"mode"`
}
type PartnerEntry struct {
	Source      string    `bson:"source,omitempty" json:"source,omitempty"`
	EventID     string    `bson:"eventId" json:"eventId"`
	Kind        string    `bson:"kind" json:"kind"`
	Title       string    `bson:"title" json:"title"`
	Amount      int64     `bson:"amount" json:"amount"`
	Credited    int64     `bson:"credited" json:"credited"`
	AvailableAt time.Time `bson:"availableAt" json:"availableAt"`
}

func ProfessionalFor(kind string, u User) bool {
	return u.Role == "planner" && kind == "wedding" || u.Role == "organizer" && kind == "general"
}
func PartnerBenefit(kind string) int64 {
	if kind == "wedding" {
		return 500
	}
	return 200
}
func QuoteEvent(kind string, owner User) CheckoutQuote {
	p, _ := ProductFor(kind)
	q := CheckoutQuote{Amount: p.PriceCents, Mode: "direct"}
	if ProfessionalFor(kind, owner) {
		q.Mode = "professional"
		q.PartnerID = owner.ID
		q.Benefit = PartnerBenefit(kind)
	}
	return q
}
func ReferralBenefit(kind string) int64 {
	switch kind {
	case "wedding":
		return 200
	case "general":
		return 100
	default:
		return 0
	}
}

func WithReferral(q CheckoutQuote, kind string, owner User) CheckoutQuote {
	benefit := ReferralBenefit(kind)
	if q.Mode == "direct" && owner.ReferralSponsor != "" && owner.ReferralSponsor != owner.ID && benefit > 0 {
		q.Mode, q.PartnerID, q.Benefit = "referral", owner.ReferralSponsor, benefit
	}
	return q
}

func PartnerCommission(q CheckoutQuote, p Payment) int64 {
	if !p.Live || q.Benefit <= 0 || p.AmountCents <= 0 || p.RefundedCents >= p.AmountCents {
		return 0
	}
	return q.Benefit * (p.AmountCents - p.RefundedCents) / p.AmountCents
}
