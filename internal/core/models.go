package core

import "time"

type User struct {
	SharedAccessOnly    bool                     `bson:"sharedAccessOnly,omitempty" json:"sharedAccessOnly,omitempty"`
	ReferralSponsor     string                   `bson:"referralSponsor,omitempty" json:"-"`
	ReferralJoined      bool                     `bson:"referralJoined,omitempty" json:"-"`
	DeletionRequested   bool                     `bson:"deletionRequested,omitempty" json:"-"`
	Mail                map[string]EmailDelivery `bson:"mail,omitempty" json:"-"`
	Product             string                   `bson:"product,omitempty" json:"product,omitempty"`
	GooglePhotoURL      string                   `bson:"googlePhotoUrl,omitempty" json:"googlePhotoUrl,omitempty"`
	AvatarVersion       int64                    `bson:"avatarVersion,omitempty" json:"avatarVersion,omitempty"`
	ReferredBy          string                   `bson:"referredBy,omitempty" json:"-"`
	AffiliateCode       string                   `bson:"affiliateCode,omitempty" json:"-"`
	AffiliateEnabled    bool                     `bson:"affiliateEnabled" json:"-"`
	CreatorPortals      []string                 `bson:"-" json:"creatorPortals"`
	Portals             []string                 `bson:"portals,omitempty" json:"portals"`
	GoogleAuthoritative bool                     `bson:"googleAuthoritative" json:"-"`
	TokenVersion        int                      `bson:"tokenVersion" json:"-"`
	IdentityPolicy      int                      `bson:"identityPolicy" json:"-"`
	ID                  string                   `bson:"_id" json:"id"`
	Email               string                   `bson:"email" json:"email"`
	Name                string                   `bson:"name" json:"name"`
	PasswordHash        string                   `bson:"passwordHash" json:"-"`
	Role                string                   `bson:"role" json:"role"` // admin, user, planner or organizer
	GoogleSub           string                   `bson:"googleSub,omitempty" json:"-"`
	CreatedAt           time.Time                `bson:"createdAt" json:"createdAt"`
}

type Event struct {
	GuestPaymentCount          int                          `bson:"-" json:"guestPaymentCount"`
	Admission                  *Admission                   `bson:"admission,omitempty" json:"admission,omitempty"`
	GuestPayments              map[string]GuestPayment      `bson:"guestPayments,omitempty" json:"-"`
	AddressReleasedAt          *time.Time                   `bson:"addressReleasedAt,omitempty" json:"addressReleasedAt,omitempty"`
	DeletionRequested          bool                         `bson:"deletionRequested,omitempty" json:"-"`
	PublishedDesign            *DesignSnapshot              `bson:"publishedDesign,omitempty" json:"-"`
	DesignVersion              int64                        `bson:"designVersion" json:"designVersion"`
	PublishedDesignVersion     int64                        `bson:"publishedDesignVersion" json:"publishedDesignVersion"`
	RevokedGuestTokens         map[string]bool              `bson:"revokedGuestTokens,omitempty" json:"-"`
	AddressChangedAfterPayment bool                         `bson:"addressChangedAfterPayment,omitempty" json:"addressChangedAfterPayment,omitempty"`
	BalanceReservationID       string                       `bson:"balanceReservationId,omitempty" json:"-"`
	BalanceAmount              int64                        `bson:"balanceAmount,omitempty" json:"-"`
	CheckoutQuotes             map[string]CheckoutQuote     `bson:"checkoutQuotes,omitempty" json:"-"`
	InvitationsEnabled         bool                         `bson:"invitationsEnabled,omitempty" json:"invitationsEnabled"`
	InvitationWebReady         bool                         `bson:"invitationWebReady,omitempty" json:"-"`
	InvitationHolds            map[string]int               `bson:"invitationHolds,omitempty" json:"-"`
	InvitationMessage          string                       `bson:"invitationMessage,omitempty" json:"invitationMessage,omitempty"`
	BackgroundImage            *ImageBackground             `bson:"backgroundImage,omitempty" json:"backgroundImage,omitempty"`
	Opening                    *Opening                     `bson:"opening,omitempty" json:"opening,omitempty"`
	Celebration                *Celebration                 `bson:"celebration,omitempty" json:"celebration,omitempty"`
	Wishlist                   Wishlist                     `bson:"wishlist,omitempty" json:"-"`
	Music                      *Music                       `bson:"music,omitempty" json:"music,omitempty"`
	AudioKeys                  []string                     `bson:"audioKeys,omitempty" json:"audioKeys,omitempty"`
	Payment                    *Payment                     `bson:"payment,omitempty" json:"-"`
	PaymentSource              string                       `bson:"paymentSource,omitempty" json:"paymentSource,omitempty"`
	TemplateID                 string                       `bson:"templateId" json:"templateId"`
	CapacityUnlimited          bool                         `bson:"capacityUnlimited" json:"capacityUnlimited"`
	Seating                    *SeatingPlan                 `bson:"seating,omitempty" json:"-"`
	DesignMode                 string                       `bson:"designMode,omitempty" json:"designMode"`
	CoupleVersion              int64                        `bson:"coupleVersion" json:"-"`
	CoupleInvites              map[string]CoupleInvite      `bson:"coupleInvites" json:"-"`
	ResponseVersion            int64                        `bson:"responseVersion" json:"-"`
	RSVPRevision               int64                        `bson:"rsvpRevision,omitempty" json:"-"`
	Responses                  map[string]Response          `bson:"responses" json:"-"`
	GiftFollowups              map[string]string            `bson:"giftFollowups,omitempty" json:"-"`
	ConfirmationFollowups      map[string]map[string]string `bson:"confirmationFollowups,omitempty" json:"-"`
	ResponseReceipts           map[string]bool              `bson:"responseReceipts" json:"-"`
	ID                         string                       `bson:"_id" json:"id"`
	Kind                       string                       `bson:"kind" json:"kind"` // wedding or general
	Slug                       string                       `bson:"slug" json:"slug"`
	Title                      string                       `bson:"title" json:"title"`
	Description                string                       `bson:"description" json:"description"`
	StartAt                    time.Time                    `bson:"startAt" json:"startAt"`
	DateChange                 *EventDateChange             `bson:"dateChange,omitempty" json:"dateChange,omitempty"`
	DateNoticePendingAt        *time.Time                   `bson:"dateNoticePendingAt,omitempty" json:"dateNoticePendingAt,omitempty"`
	TimeZone                   string                       `bson:"timeZone" json:"timeZone"`
	Organizer                  string                       `bson:"organizer" json:"organizer"`
	Location                   string                       `bson:"location" json:"location"`
	IsVirtual                  bool                         `bson:"isVirtual" json:"isVirtual"`
	MapURL                     string                       `bson:"mapUrl" json:"mapUrl"`
	VirtualURL                 string                       `bson:"virtualUrl" json:"virtualUrl"`
	Capacity                   int                          `bson:"capacity" json:"capacity"`
	MaybeEnabled               *bool                        `bson:"maybeEnabled,omitempty" json:"maybeEnabled,omitempty"`
	MaybeHoldHours             int                          `bson:"maybeHoldHours" json:"maybeHoldHours"`
	Template                   string                       `bson:"template" json:"template"`
	AccentColor                string                       `bson:"accentColor" json:"accentColor"`
	IsDemo                     bool                         `bson:"isDemo,omitempty" json:"isDemo"`
	Sections                   []Section                    `bson:"sections,omitempty" json:"sections"`
	PhotoKeys                  []string                     `bson:"photoKeys" json:"photoKeys"`
	OwnerID                    string                       `bson:"ownerId" json:"ownerId"`
	CoupleUserIDs              []string                     `bson:"coupleUserIds" json:"coupleUserIds"`
	PaymentStatus              string                       `bson:"paymentStatus" json:"paymentStatus"` // unpaid, pending, paid
	CheckoutID                 string                       `bson:"checkoutId" json:"-"`
	PublishedAt                *time.Time                   `bson:"publishedAt" json:"publishedAt"`
	CreatedAt                  time.Time                    `bson:"createdAt" json:"createdAt"`
	UpdatedAt                  time.Time                    `bson:"updatedAt" json:"updatedAt"`
}

type Section struct {
	When      string        `bson:"when,omitempty" json:"when,omitempty"`
	GuestText *FlyerElement `bson:"guestText,omitempty" json:"guestText,omitempty"`
	Canvas    *FlyerCanvas  `bson:"canvas,omitempty" json:"canvas,omitempty"`
	ID        string        `bson:"id" json:"id"`
	Icon      string        `bson:"icon" json:"icon"`
	Heading   string        `bson:"heading" json:"heading"`
	Body      string        `bson:"body" json:"body"`
	PhotoKey  string        `bson:"photoKey,omitempty" json:"photoKey,omitempty"`
}

type InvitationMessageSnapshot struct {
	Text   string    `bson:"text"`
	SentAt time.Time `bson:"sentAt"`
}

type Guest struct {
	InitialInvitationText   *InvitationMessageSnapshot `bson:"initialInvitationText,omitempty" json:"-"`
	InitialInvitationPoll   *InvitationMessageSnapshot `bson:"initialInvitationPoll,omitempty" json:"-"`
	InitialInvitationPollID string                     `bson:"initialInvitationPollId,omitempty" json:"-"`

	SendClaim               string     `bson:"sendClaim,omitempty" json:"-"`
	InvitationTextMessageID string     `bson:"invitationTextMessageId,omitempty" json:"-"`
	QueuePosition           int64      `bson:"queuePosition" json:"queuePosition"`
	SendState               string     `bson:"sendState,omitempty" json:"sendState,omitempty"`
	SendStartedAt           *time.Time `bson:"sendStartedAt,omitempty" json:"-"`
	LastName                string     `bson:"lastName" json:"lastName"`
	Family                  string     `bson:"family" json:"family"`
	Gender                  string     `bson:"gender" json:"gender"`
	Companions              []Person   `bson:"companions" json:"companions"`
	AttendingSeats          int        `bson:"-" json:"attendingSeats"`
	PartyRegistered         bool       `bson:"-" json:"partyRegistered"`
	ID                      string     `bson:"_id" json:"id"`
	EventID                 string     `bson:"eventId" json:"eventId"`
	Name                    string     `bson:"name" json:"name"`
	Phone                   string     `bson:"phone" json:"phone"`
	Seats                   int        `bson:"seats" json:"seats"`
	Response                string     `bson:"response" json:"response"` // pending, going, not_going, maybe
	MaybeReason             string     `bson:"maybeReason" json:"maybeReason"`
	MaybeExpiresAt          *time.Time `bson:"maybeExpiresAt" json:"maybeExpiresAt"`
	InviteToken             string     `bson:"inviteToken" json:"-"`
	InvitationMessageID     string     `bson:"invitationMessageId" json:"-"`
	PollRevision            int64      `bson:"pollRevision,omitempty" json:"-"`
	PollSentAt              *time.Time `bson:"pollSentAt,omitempty" json:"-"`
	SentAt                  *time.Time `bson:"sentAt" json:"sentAt"`
	RespondedAt             *time.Time `bson:"respondedAt" json:"respondedAt"`
	CreatedAt               time.Time  `bson:"createdAt" json:"createdAt"`
}

type CoupleInvite struct {
	Delivery  string    `bson:"delivery,omitempty" json:"delivery"`
	ID        string    `bson:"_id" json:"id"`
	EventID   string    `bson:"eventId" json:"eventId"`
	Email     string    `bson:"email" json:"email"`
	TokenHash string    `bson:"tokenHash" json:"-"`
	ExpiresAt time.Time `bson:"expiresAt" json:"expiresAt"`
	Accepted  bool      `bson:"accepted" json:"accepted"`
}

type Receipt struct {
	ID        string    `bson:"_id" json:"id"`
	EventID   string    `bson:"eventId" json:"eventId"`
	Provider  string    `bson:"provider" json:"provider"`
	CreatedAt time.Time `bson:"createdAt" json:"createdAt"`
}
