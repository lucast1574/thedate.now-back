package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/google/uuid"
	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"regexp"
	"sort"
	"time"
)

var affiliatePattern = regexp.MustCompile(`^[a-f0-9]{24}$`)

type affiliateReferrer struct {
	ID     string `bson:"_id"`
	Joined bool   `bson:"referralJoined"`
}

func (a affiliateReferrer) sponsor() string {
	if a.Joined {
		return a.ID
	}
	return ""
}
func (s *server) referrer(r *http.Request, code, invite string) affiliateReferrer {
	if invite != "" || !affiliatePattern.MatchString(code) {
		return affiliateReferrer{}
	}
	var a affiliateReferrer
	if s.db.Collection("users").FindOne(r.Context(), bson.M{"affiliateCode": code, "affiliateEnabled": true, "role": bson.M{"$ne": "admin"}}).Decode(&a) != nil {
		return affiliateReferrer{}
	}
	return a
}

func (s *server) affiliateJoin(w http.ResponseWriter, r *http.Request) {
	u, e := s.user(r)
	if e != nil {
		bad(w, 401, "Sign in required")
		return
	}
	if u.Role == "admin" {
		bad(w, 403, "Admin courtesy accounts are not commission eligible")
		return
	}
	repo := mongostore.Affiliates{DB: s.db}
	if _, e = repo.EnableDefaults(r.Context(), u.ID); e == nil {
		_, e = s.db.Collection("users").UpdateOne(r.Context(), bson.M{"_id": u.ID, "role": bson.M{"$ne": "admin"}}, bson.M{"$set": bson.M{"referralJoined": true}})
	}
	if e != nil {
		bad(w, 500, "Could not activate referrals")
		return
	}
	s.affiliateOverview(w, r)
}
func (s *server) affiliateOverview(w http.ResponseWriter, r *http.Request) {
	u, e := s.user(r)
	if e != nil {
		bad(w, 401, "Sign in required")
		return
	}
	if u.Role == "admin" {
		bad(w, 403, "Admin courtesy accounts are not commission eligible")
		return
	}
	repo := mongostore.Affiliates{DB: s.db}
	entries, e := repo.PartnerEntries(r.Context(), u.ID, time.Now().UTC())
	if e != nil {
		bad(w, 500, "Could not load partner events")
		return
	}
	pending := int64(0)
	for index, entry := range entries {
		pending += entry.Amount - entry.Credited
		if entry.Source == "referral" {
			opaque := sha256.Sum256([]byte(entry.EventID))
			entries[index].EventID = hex.EncodeToString(opaque[:])
		}
	}
	managed, _ := s.db.Collection("events").CountDocuments(r.Context(), bson.M{"ownerId": u.ID, "isDemo": bson.M{"$ne": true}})
	wallet, e := repo.Wallet(r.Context(), u.ID)

	if e != nil {
		bad(w, 500, "Could not load affiliate account")
		return
	}
	rows := []core.Withdrawal{}
	for _, v := range wallet.Withdrawals {
		rows = append(rows, v)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CreatedAt.After(rows[j].CreatedAt) })
	count, e := s.db.Collection("users").CountDocuments(r.Context(), bson.M{"referredBy": u.ID})
	if e != nil {
		bad(w, 500, "Could not load referrals")
		return
	}
	code := ""
	if (u.ReferralJoined || s.professionalAffiliate(u)) && wallet.Enabled {
		code = wallet.Code
	}
	kind := s.product
	if kind == "" {
		kind = u.Product
	}
	reply(w, 200, map[string]any{"rewardCents": core.ReferralBenefit(kind), "partnerEvents": entries, "pendingCents": pending, "managedEvents": managed, "code": code, "enabled": code != "", "joined": u.ReferralJoined, "availableCents": wallet.Balance, "earnedCents": wallet.Earned, "referrals": count, "conversions": len(wallet.Entries), "withdrawals": rows, "commissionBps": core.CommissionBPS, "minimumWithdrawalCents": core.MinimumWithdrawalCents})
}
func (s *server) affiliateWithdraw(w http.ResponseWriter, r *http.Request) {
	u, e := s.user(r)
	if e != nil {
		bad(w, 401, "Sign in required")
		return
	}
	if u.Role == "admin" || (!u.ReferralJoined && !s.professionalAffiliate(u)) {
		bad(w, 403, "Affiliate account required")
		return
	}
	var in struct {
		Amount  int64  `json:"amountCents"`
		Method  string `json:"method"`
		Details string `json:"details"`
	}
	if decode(r, &in) != nil || in.Amount < core.MinimumWithdrawalCents || in.Amount > 100000000 || len(in.Method) < 2 || len(in.Method) > 40 || len(in.Details) < 5 || len(in.Details) > 500 || u.Role == "admin" {
		bad(w, 400, "Valid payment details and minimum USD 10 required")
		return
	}
	now := time.Now().UTC()
	if _, err := (mongostore.Affiliates{DB: s.db}).PartnerEntries(r.Context(), u.ID, now); err != nil {
		bad(w, 500, "Could not release available credit")
		return
	}
	entry := core.Withdrawal{ID: uuid.NewString(), AmountCents: in.Amount, Method: in.Method, Details: in.Details, Status: "pending", CreatedAt: now, UpdatedAt: now}
	if e = (mongostore.Affiliates{DB: s.db}).Reserve(r.Context(), u.ID, entry); e != nil {
		bad(w, 409, "Insufficient available balance")
		return
	}
	reply(w, 201, entry)
}

func (s *server) professionalAffiliate(u core.User) bool {
	if s.product != "" {
		return core.ProfessionalFor(s.product, u)
	}
	return u.Role == "planner" || u.Role == "organizer"
}
