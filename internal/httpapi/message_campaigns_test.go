package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"github.com/lucast1574/thedate.now-back/internal/testutil"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestCampaignSendsPrivateDateNoticeOnceAndPreservesInvitation(t *testing.T) {
	ctx := context.Background()
	db := testutil.Mongo(t)
	s := &server{db: db, secret: []byte(strings.Repeat("x", 48))}
	u := core.User{ID: "owner", Email: "owner@example.test", Role: "planner"}
	now := time.Now().UTC().Truncate(time.Millisecond)
	e := core.Event{ID: "event", Kind: "wedding", OwnerID: u.ID, PaymentStatus: "paid", PublishedAt: &now,
		Title: "Ana y Sol", Slug: "ana-y-sol", StartAt: now.AddDate(0, 1, 0), TimeZone: "America/Bogota",
		ResponseVersion: 3,
		DateChange:      &core.EventDateChange{Revision: 3, StartAt: now.AddDate(0, 0, 15)}}
	g := core.Guest{ID: "invited", EventID: e.ID, Phone: "+51999111222", InviteToken: strings.Repeat("a", 48),
		SentAt: &now, InvitationMessageID: "original-poll"}
	if _, err := db.Collection("users").InsertOne(ctx, u); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("events").InsertOne(ctx, e); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("guests").InsertMany(ctx, []core.Guest{
		g, {ID: "waiting", EventID: e.ID, Phone: "+51999111223"}, {ID: "other-event", EventID: "other", Phone: "+51999111224"},
	}); err != nil {
		t.Fatal(err)
	}
	token, _ := s.sign(u, "password")
	payloads := make(chan map[string]any, 4)
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		payloads <- payload
		reply(w, 200, map[string]string{"id": "notice-id"})
	}))
	defer provider.Close()
	previous := wazendClient
	wazendClient = provider.Client()
	defer func() { wazendClient = previous }()
	t.Setenv("WAZEND_WEDDING_BASE_URL", provider.URL)
	t.Setenv("WAZEND_WEDDING_API_KEY", "test")
	t.Setenv("WAZEND_WEDDING_SESSION", "session")
	t.Setenv("PERSONAL_INVITATION_LINKS", "false")
	for range 2 {
		// Two clients confirming the same date revision must share one campaign.
		body, _ := json.Marshal(campaignInput{RequestID: uuid.NewString(), Kind: "date_change", Expected: 1, StartAt: e.StartAt, TimeZone: e.TimeZone, Revision: 3})
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
		r.SetPathValue("id", e.ID)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.messageCampaigns(w, r)
		if w.Code != http.StatusAccepted {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() { s.processCampaignMessage(ctx) })
	}
	workers.Wait()
	if len(payloads) != 1 {
		t.Fatalf("expected one send, got %d", len(payloads))
	}
	payload := <-payloads
	if payload["chatId"] != "51999111222@c.us" || !strings.Contains(payload["text"].(string), "/rsvp/"+g.InviteToken) ||
		!strings.Contains(payload["text"].(string), guestEventDate(e.StartAt, e.TimeZone)) {
		t.Fatalf("incorrect private notice: %+v", payload)
	}
	items, err := (mongostore.MessageCampaigns{DB: db}).List(ctx, e.ID)
	if err != nil || len(items) != 1 || items[0].Sent != 1 || items[0].Pending != 0 {
		t.Fatalf("incorrect campaign state: %+v, %v", items, err)
	}
	var saved core.Guest
	if err = db.Collection("guests").FindOne(ctx, bson.M{"_id": g.ID}).Decode(&saved); err != nil ||
		saved.InvitationMessageID != g.InvitationMessageID || saved.SentAt == nil || !saved.SentAt.Equal(now) {
		t.Fatalf("original invitation changed: %+v, %v", saved, err)
	}

	reminderID := uuid.NewString()
	for _, requestID := range []string{reminderID, reminderID, uuid.NewString()} {
		body, _ := json.Marshal(campaignInput{RequestID: requestID, Kind: "reminder", Expected: 1, StartAt: e.StartAt, TimeZone: e.TimeZone, Revision: 3})
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
		r.SetPathValue("id", e.ID)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.messageCampaigns(w, r)
		if w.Code != http.StatusAccepted {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for range 4 {
		workers.Go(func() { s.processCampaignMessage(ctx) })
	}
	workers.Wait()
	if len(payloads) != 2 {
		t.Fatalf("expected a reminder per new request ID, got %d", len(payloads))
	}
	for range 2 {
		payload := <-payloads
		text := payload["text"].(string)
		if payload["chatId"] != "51999111222@c.us" || !strings.Contains(text, "Te recordamos") ||
			!strings.Contains(text, "/rsvp/"+g.InviteToken) {
			t.Fatalf("incorrect private reminder: %+v", payload)
		}
	}

	nextDate := e.StartAt.AddDate(0, 0, 7)
	in := core.EventInput{
		Kind: e.Kind, Slug: e.Slug, Title: e.Title, StartAt: nextDate, TimeZone: e.TimeZone,
		Template: "classic", DesignMode: "flyer", TemplateID: "wedding-blank", AccentColor: "#79432d",
		Organizer: "Ana", Location: "Bogotá", MapURL: "https://maps.google.com/",
		CapacityUnlimited: true, DateNoticeConfirmed: true,
	}
	if err := s.responses().UpdateEvent(ctx, e.ID, in); err != nil {
		t.Fatal(err)
	}
	repo := mongostore.MessageCampaigns{DB: db}
	pending, err := repo.PendingDateNotice(ctx)
	if err != nil || pending.DateChange == nil || pending.DateChange.Revision != 4 || !pending.StartAt.Equal(nextDate) {
		t.Fatalf("date save did not persist its automatic notice: %+v, %v", pending.DateChange, err)
	}
	later := pending.DateNoticePendingAt.Add(time.Minute)
	if _, err = db.Collection("guests").UpdateByID(ctx, "waiting", bson.M{"$set": bson.M{"sentAt": later}}); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		workers.Go(func() { s.processCampaignMessage(ctx) })
	}
	workers.Wait()
	if len(payloads) != 2 {
		t.Fatalf("automatic notice should send once to guests invited before the edit, got %d sends", len(payloads))
	}
	payload = <-payloads
	if payload["chatId"] != "51999111222@c.us" || !strings.Contains(payload["text"].(string), guestEventDate(nextDate, e.TimeZone)) {
		t.Fatalf("incorrect automatic notice: %+v", payload)
	}
	if poll := <-payloads; poll["poll"] == nil || poll["chatId"] != "51999111222@c.us" {
		t.Fatalf("incorrect automatic poll: %+v", poll)
	}
	if err := s.responses().UpdateEvent(ctx, e.ID, in); err != nil {
		t.Fatal(err)
	}
	s.processCampaignMessage(ctx)
	if len(payloads) != 0 {
		t.Fatal("saving the same date created another notice")
	}
	in.StartAt, in.DateNoticeConfirmed = nextDate.AddDate(0, 0, 1), false
	if err := s.responses().UpdateEvent(ctx, e.ID, in); err != nil {
		t.Fatal(err)
	}
	s.processCampaignMessage(ctx)
	if len(payloads) != 2 {
		t.Fatal("the server must reconfirm after another date change from an older client")
	}
}
