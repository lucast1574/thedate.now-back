package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"github.com/lucast1574/thedate.now-back/internal/testutil"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/api/idtoken"
)

func TestSharedAccessLifecycle(t *testing.T) {
	for _, kind := range []string{"wedding", "general"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("GOOGLE_CLIENT_ID", "qa-google-client")
			ctx := context.Background()
			db := testutil.Mongo(t)
			s := &server{db: db, product: kind, secret: []byte(strings.Repeat("q", 32)),
				verifyGoogle: func(_ context.Context, token, _ string) (*idtoken.Payload, error) {
					return &idtoken.Payload{Subject: "qa-" + token, Claims: map[string]any{"email": token + "@gmail.com", "email_verified": true}}, nil
				},
			}
			if err := mongostore.EnsureIndexes(ctx, db); err != nil {
				t.Fatal(err)
			}
			register := func(email, invite string, status int) testLogin {
				t.Helper()
				body := fmt.Sprintf(`{"email":%q,"password":"QA-fixture-only-2026","name":"Cuenta de pruebas","inviteToken":%q}`, email, invite)
				w := routeRequest(t, s, "", "POST", "/auth/register", body, status)
				if status != 201 {
					return testLogin{}
				}
				return decodeLogin(t, w)
			}
			professional := register("professional@example.test", "", 201)
			routeRequest(t, s, professional.Token, "POST", "/profile/professional", "", 200)
			existing := register("existing@gmail.com", "", 201)
			now := time.Now().UTC()
			events := []any{
				core.Event{ID: "shared", Kind: kind, Slug: "qa-shared", Title: "QA shared", OwnerID: professional.User.ID, PaymentStatus: "paid", StartAt: now.Add(48 * time.Hour), TimeZone: "UTC"},
				core.Event{ID: "private", Kind: kind, Slug: "qa-private", Title: "QA private", OwnerID: professional.User.ID, PaymentStatus: "paid", StartAt: now.Add(48 * time.Hour), TimeZone: "UTC"},
			}
			if _, err := db.Collection("events").InsertMany(ctx, events); err != nil {
				t.Fatal(err)
			}
			invite := func(email, token string, expire time.Time) {
				t.Helper()
				if err := s.couples().Invite(ctx, "shared", core.CoupleInvite{ID: token[:8], Email: email, EventID: "shared", TokenHash: hashToken(token), ExpiresAt: expire}); err != nil {
					t.Fatal(err)
				}
			}
			token := strings.Repeat("1", 48)
			path := "/access-invites/" + token
			invite("celebrated@example.test", token, now.Add(time.Hour))
			if w := routeRequest(t, s, "", "GET", path, "", 200); !strings.Contains(w.Body.String(), "invitedBy") {
				t.Fatal("missing inviter")
			}
			register("wrong@example.test", token, 403)
			register("wrong@example.test", strings.Repeat("0", 48), 403)
			celebrated := register("celebrated@example.test", token, 201)
			if !celebrated.User.SharedAccessOnly || celebrated.User.Role != "user" {
				t.Fatal("new collaborator got creator access")
			}
			routeRequest(t, s, celebrated.Token, "POST", path+"/accept", "", 200)
			routeRequest(t, s, celebrated.Token, "POST", path+"/accept", "", 404)
			routeRequest(t, s, celebrated.Token, "GET", "/events/shared/guests", "", 200)
			routeRequest(t, s, celebrated.Token, "GET", "/events/private/guests", "", 404)
			routeRequest(t, s, celebrated.Token, "GET", "/events/shared/collaborators", "", 404)
			routeRequest(t, s, celebrated.Token, "POST", "/events/shared/checkout", "", 404)
			routeRequest(t, s, celebrated.Token, "POST", "/profile/professional", "", 403)
			draft, _ := json.Marshal(core.EventInput{Kind: kind, Slug: "qa-own", Title: "QA own", StartAt: now.Add(time.Hour), Organizer: "QA", Location: "Bogotá", MapURL: "https://maps.google.com/", TimeZone: "UTC", Template: "classic", AccentColor: "#112233", Capacity: 25})
			routeRequest(t, s, celebrated.Token, "POST", "/events", string(draft), 403)
			if w := routeRequest(t, s, celebrated.Token, "GET", "/events", "", 200); strings.Contains(w.Body.String(), "qa-private") || strings.Contains(w.Body.String(), "isDemo\":true") {
				t.Fatal("restricted listing leaked private event or demo")
			}
			routeRequest(t, s, celebrated.Token, "POST", "/affiliates/join", "", 200)
			routeRequest(t, s, celebrated.Token, "POST", "/events", string(draft), 403)

			expired := strings.Repeat("4", 48)
			invite("expired@example.test", expired, now.Add(-time.Hour))
			register("expired@example.test", expired, 403)
			existingInvite := strings.Repeat("2", 48)
			invite(existing.User.Email, existingInvite, now.Add(time.Hour))
			googleBody := fmt.Sprintf(`{"idToken":"existing","portal":%q,"inviteToken":%q}`, kind, existingInvite)
			googleExisting := decodeLogin(t, routeRequest(t, s, "", "POST", "/auth/google", googleBody, 200))
			if googleExisting.User.SharedAccessOnly || googleExisting.User.ID != existing.User.ID {
				t.Fatal("existing account lost its identity or creator access")
			}
			routeRequest(t, s, googleExisting.Token, "POST", "/access-invites/"+existingInvite+"/accept", "", 200)
			routeRequest(t, s, professional.Token, "DELETE", "/events/shared/collaborators/"+existing.User.ID, "", 200)
			routeRequest(t, s, googleExisting.Token, "GET", "/events/shared/guests", "", 404)

			newGoogleInvite := strings.Repeat("3", 48)
			invite("new-google@gmail.com", newGoogleInvite, now.Add(time.Hour))
			googleBody = fmt.Sprintf(`{"idToken":"new-google","portal":%q,"inviteToken":%q}`, kind, newGoogleInvite)
			googleNew := decodeLogin(t, routeRequest(t, s, "", "POST", "/auth/google", googleBody, 200))
			if !googleNew.User.SharedAccessOnly {
				t.Fatal("Google registration granted creator access")
			}
			routeRequest(t, s, googleNew.Token, "POST", "/access-invites/"+newGoogleInvite+"/accept", "", 200)

			for range 2 {
				routeRequest(t, s, celebrated.Token, "POST", "/profile/own-events", "", 200)
			}
			routeRequest(t, s, celebrated.Token, "POST", "/events", string(draft), 201)
			routeRequest(t, s, celebrated.Token, "GET", "/events/shared/guests", "", 200)
			routeRequest(t, s, professional.Token, "DELETE", "/events/shared/collaborators/"+celebrated.User.ID, "", 200)
			routeRequest(t, s, celebrated.Token, "GET", "/events/shared/guests", "", 404)
		})
	}
}

func TestReferralOptInFirstPaymentAndPrivacy(t *testing.T) {
	for _, kind := range []string{"wedding", "general"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			db := testutil.Mongo(t)
			s := &server{db: db, product: kind, secret: []byte(strings.Repeat("q", 32))}
			if err := mongostore.EnsureIndexes(ctx, db); err != nil {
				t.Fatal(err)
			}
			sponsor := core.User{ID: "qa-sponsor", Name: "QA celebrant", Email: "celebrant@example.test", Role: "user", Product: kind, SharedAccessOnly: true, AffiliateCode: strings.Repeat("a", 24), AffiliateEnabled: true}
			if _, err := db.Collection("users").InsertOne(ctx, sponsor); err != nil {
				t.Fatal(err)
			}
			token, _ := s.sign(sponsor, "password")
			type activity struct {
				Code           string
				Joined         bool
				PendingCents   int64
				AvailableCents int64
				PartnerEvents  []core.PartnerEntry
			}
			read := func(method, path string) activity {
				t.Helper()
				var result activity
				if err := json.Unmarshal(routeRequest(t, s, token, method, path, "", 200).Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				return result
			}
			if got := read("GET", "/affiliates"); got.Joined || got.Code != "" {
				t.Fatal("affiliate active without opt-in")
			}
			routeRequest(t, s, token, "POST", "/affiliates/withdrawals", `{}`, 403)
			for range 2 {
				if got := read("POST", "/affiliates/join"); !got.Joined || got.Code != sponsor.AffiliateCode {
					t.Fatal(got)
				}
			}
			buyer := decodeLogin(t, routeRequest(t, s, "", "POST", "/auth/register", fmt.Sprintf(`{"email":"friend@example.test","name":"QA Friend","password":"QA-fixture-only-2026","referralCode":%q}`, sponsor.AffiliateCode), 201))
			var account core.User
			if err := db.Collection("users").FindOne(ctx, bson.M{"_id": buyer.User.ID}).Decode(&account); err != nil {
				t.Fatal(err)
			}
			quote := core.WithReferral(core.QuoteEvent(kind, account), kind, account)
			if quote.PartnerID != sponsor.ID || quote.Mode != "referral" || quote.Benefit != core.ReferralBenefit(kind) {
				t.Fatal(quote)
			}
			product, _ := core.ProductFor(kind)
			account.Role = product.Role
			if q := core.WithReferral(core.QuoteEvent(kind, account), kind, account); q.PartnerID != buyer.User.ID || q.Mode != "professional" {
				t.Fatal("professional payment was overridden", q)
			}
			pay := func(id string, live bool) core.Event {
				return core.Event{ID: id, Kind: kind, Title: "Private buyer event", OwnerID: buyer.User.ID, PaymentSource: "stripe", Payment: &core.Payment{SessionID: id, Live: live, AmountCents: quote.Amount, PaidAt: time.Now().UTC()}, CheckoutQuotes: map[string]core.CheckoutQuote{id: quote}}
			}
			repo := mongostore.Affiliates{DB: db}
			if err := repo.Convert(ctx, buyer.User.ID, pay("test-payment", false)); err != nil {
				t.Fatal(err)
			}
			first := pay("first-private-event", true)
			var group sync.WaitGroup
			for range 6 {
				group.Go(func() {
					if err := repo.Convert(ctx, buyer.User.ID, first); err != nil {
						t.Error(err)
					}
				})
			}
			group.Wait()
			if err := repo.Convert(ctx, buyer.User.ID, pay("second-private-event", true)); err != nil {
				t.Fatal(err)
			}
			got := read("GET", "/affiliates")
			if got.PendingCents != quote.Benefit || got.AvailableCents != 0 || len(got.PartnerEvents) != 1 {
				t.Fatal(got)
			}
			entry := got.PartnerEvents[0]
			if entry.Title != "" || entry.EventID == first.ID || entry.Source != "referral" {
				t.Fatal("private event leaked", entry)
			}
			wallet, err := repo.PartnerEntries(ctx, sponsor.ID, time.Now().Add(8*24*time.Hour))
			if err != nil || len(wallet) != 1 || wallet[0].Credited != quote.Benefit {
				t.Fatal(wallet, err)
			}
			first.Payment.RefundedCents = first.Payment.AmountCents
			if err := repo.Convert(ctx, buyer.User.ID, first); err != nil {
				t.Fatal(err)
			}
			got = read("GET", "/affiliates")
			if got.AvailableCents != 0 || got.PendingCents != 0 || got.PartnerEvents[0].Amount != 0 {
				t.Fatal(got)
			}
		})
	}
}
