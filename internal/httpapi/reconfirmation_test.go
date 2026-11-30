package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"github.com/lucast1574/thedate.now-back/internal/testutil"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestRescheduleReconfirmsWithNewWhatsAppPoll(t *testing.T) {
	for _, kind := range []string{"general", "wedding"} {
		for _, change := range []string{"date", "location", "both"} {
			t.Run(kind+"/"+change, func(t *testing.T) {
				testRescheduleReconfirmation(t, kind, change)
			})
		}
	}
}

func testRescheduleReconfirmation(t *testing.T, kind, change string) {
	ctx := context.Background()
	db := testutil.Mongo(t)
	s := &server{db: db, secret: []byte(strings.Repeat("x", 48))}
	now := time.Now().UTC().Truncate(time.Millisecond)
	sent := now.Add(-96 * time.Hour)
	event := core.Event{
		ID: "event", OwnerID: "owner", Kind: kind, Slug: "celebracion",
		Title: "Nuestra celebración", PaymentStatus: "paid", PublishedAt: &sent,
		StartAt: now.AddDate(0, 1, 0), TimeZone: "America/Lima", Location: "Salón Norte",
		MapURL: "https://maps.google.com/?q=norte", Capacity: 3, ResponseVersion: 1,
		MaybeHoldHours: 24, Seating: &core.SeatingPlan{
			Version: 2, Assignments: map[string]string{"invited~0": "table", "unsent~0": "table"},
		},
		Responses: map[string]core.Response{
			"invited": {Choice: "going", Seats: 1, Finalized: true, ProviderTimestamp: now.Unix() - 100},
			"unsent":  {Choice: "going", Seats: 1},
		},
	}
	g := core.Guest{ID: "invited", EventID: event.ID, Phone: "+51999111222", InviteToken: strings.Repeat("a", 48),
		SentAt: &sent, InvitationMessageID: "poll-old", Seats: 1, Response: "pending"}
	if _, err := db.Collection("events").InsertOne(ctx, event); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("guests").InsertMany(ctx, []core.Guest{
		g, {ID: "unsent", EventID: event.ID, Phone: "+51999111223", Response: "pending"},
	}); err != nil {
		t.Fatal(err)
	}
	u := core.User{ID: "owner", Email: "owner@example.test", Role: "planner"}
	if _, err := db.Collection("users").InsertOne(ctx, u); err != nil {
		t.Fatal(err)
	}

	const session = "test-session"
	secret := strings.Repeat("test-hmac", 6)
	base := "WAZEND_" + strings.ToUpper(kind) + "_"
	requests := make(chan string, 10)
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Session, ChatID, Text string
			Poll                  struct{ Name string }
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.Session != session || payload.ChatID != "51999111222@c.us" {
			t.Errorf("wrong WhatsApp destination: %+v", payload)
		}
		requests <- r.URL.Path
		switch r.URL.Path {
		case "/api/sendText":
			if !strings.Contains(payload.Text, "/rsvp/"+g.InviteToken) || !strings.Contains(payload.Text, invitationBrand(kind)) ||
				(!strings.Contains(payload.Text, "Salón Sur") && change != "date") {
				t.Errorf("wrong invitation text: %s", payload.Text)
			}
			reply(w, 200, map[string]string{"id": "text-new"})
		case "/api/sendPoll":
			if payload.Poll.Name == "" {
				t.Error("missing attendance poll")
			}
			reply(w, 200, map[string]string{"id": "poll-new"})
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer provider.Close()
	previous := wazendClient
	wazendClient = provider.Client()
	defer func() { wazendClient = previous }()
	t.Setenv(base+"BASE_URL", provider.URL)
	t.Setenv(base+"API_KEY", "test")
	t.Setenv(base+"SESSION", session)
	t.Setenv(base+"WEBHOOK_HMAC", secret)
	t.Setenv("PERSONAL_INVITATION_LINKS", "false")

	in := core.EventInput{
		Kind: kind, Slug: event.Slug, Title: event.Title, StartAt: event.StartAt, TimeZone: event.TimeZone,
		Template: "classic", DesignMode: "flyer", TemplateID: kind + "-blank", AccentColor: "#79432d",
		Organizer: "Ana", Location: event.Location, MapURL: event.MapURL, Capacity: 3, MaybeHoldHours: 24,
	}
	if change != "location" {
		in.StartAt = event.StartAt.AddDate(0, 0, 7)
	}
	if change != "date" {
		in.Location, in.MapURL = "Salón Sur", "https://maps.google.com/?q=sur"
	}
	body, _ := json.Marshal(in)
	token, _ := s.sign(u, "password")
	update := httptest.NewRequest(http.MethodPatch, "/events/"+event.ID, strings.NewReader(string(body)))
	update.Header.Set("Authorization", "Bearer "+token)
	update.SetPathValue("id", event.ID)
	result := httptest.NewRecorder()
	s.updateEvent(result, update)
	if result.Code != http.StatusOK {
		t.Fatal(result.Code, result.Body.String())
	}
	repo := mongostore.Responses{DB: db}
	snapshot := func() core.Event {
		t.Helper()
		e, err := repo.Snapshot(ctx, event.ID)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	updated := snapshot()
	if updated.RSVPRevision == 0 || updated.Responses[g.ID].Choice != "pending" || updated.Responses["unsent"].Choice != "going" ||
		updated.Seating.Assignments["invited~0"] != "" || updated.Seating.Assignments["unsent~0"] != "table" ||
		updated.InvitationHolds[g.ID] != 1 || !updated.StartAt.Equal(in.StartAt) || updated.Location != in.Location {
		t.Fatalf("invalid reset: %+v, %+v", updated.Responses, updated.Seating)
	}
	wazendPollVote(t, s, session, secret, "old-before-send", "poll-old", "No", "ignored")
	s.expireUnansweredInvitations(ctx)
	if got := snapshot().Responses[g.ID].Choice; got != "pending" {
		t.Fatalf("old delivery changed pending RSVP: %s", got)
	}
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() { s.processCampaignMessage(ctx) })
	}
	workers.Wait()
	if len(requests) != 2 || <-requests != "/api/sendText" || <-requests != "/api/sendPoll" {
		t.Fatal("expected one invitation followed by one poll")
	}
	if err := db.Collection("guests").FindOne(ctx, bson.M{"_id": g.ID}).Decode(&g); err != nil {
		t.Fatal(err)
	}
	if g.PollRevision != updated.RSVPRevision || g.InvitationMessageID != "poll-new" || g.SentAt == nil || !g.SentAt.Equal(sent) ||
		g.PollSentAt == nil || !g.PollSentAt.After(sent) {
		t.Fatalf("new poll was not activated: %+v", g)
	}
	s.expireUnansweredInvitations(ctx)
	wazendPollVote(t, s, session, secret, "old-after-send", "poll-old", "No", "unmatched")
	if got := snapshot().Responses[g.ID].Choice; got != "pending" {
		t.Fatalf("old poll changed pending RSVP: %s", got)
	}
	wazendPollVote(t, s, session, secret, "new-vote", "poll-new", "No", "processed")
	if got := snapshot().Responses[g.ID].Choice; got != "not_going" {
		t.Fatalf("new poll failed to save RSVP: %s", got)
	}
}

func wazendPollVote(t *testing.T, s *server, session, secret, id, poll, answer, want string) {
	t.Helper()
	body := fmt.Sprintf(`{"event":"poll.vote","session":%q,"id":%q,"payload":{"poll":{"id":%q,"fromMe":true},"vote":{"selectedOptions":[%q],"timestamp":%d}}}`,
		session, id, poll, answer, time.Now().Unix())
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write([]byte(body))
	r := httptest.NewRequest(http.MethodPost, "/webhooks/wazend", strings.NewReader(body))
	r.Header.Set("X-Webhook-Timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
	r.Header.Set("X-Webhook-Hmac", hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	s.wazendWebhook(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"`+want+`"`) {
		t.Fatalf("vote %s: got %d %s, want %s", id, w.Code, w.Body.String(), want)
	}
}
