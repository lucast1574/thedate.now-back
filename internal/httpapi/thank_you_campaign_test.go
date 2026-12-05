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
	"github.com/lucast1574/thedate.now-back/internal/testutil"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestClosedEventAcceptsOneThankYouAfterAddressRelease(t *testing.T) {
	ctx := context.Background()
	db := testutil.Mongo(t)
	s := &server{db: db, secret: []byte(strings.Repeat("x", 48))}
	owner := core.User{ID: "owner", Email: "owner@example.test", Role: "organizer"}
	collaborator := core.User{ID: "collaborator", Email: "collaborator@example.test", Role: "organizer"}
	if _, err := db.Collection("users").InsertMany(ctx, []core.User{owner, collaborator}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	e := core.Event{ID: "past-event", Kind: "general", OwnerID: owner.ID, CoupleUserIDs: []string{collaborator.ID},
		StartAt: now.AddDate(0, 0, -2), TimeZone: "America/Bogota", Title: "Celebración",
		PaymentStatus: "paid", PublishedAt: &now, AddressReleasedAt: &now}
	future := e
	future.ID, future.StartAt, future.AddressReleasedAt = "future-event", now.AddDate(0, 0, 2), nil
	if _, err := db.Collection("events").InsertMany(ctx, []core.Event{e, future}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("guests").InsertMany(ctx, []core.Guest{
		{ID: "one", EventID: e.ID, Phone: "+51999111222", InitialInvitationText: &core.InvitationMessageSnapshot{Text: "Invitación original", SentAt: e.StartAt}},
		{ID: "two", EventID: e.ID, Phone: "+51999111223"},
		{ID: "removing", EventID: e.ID, Phone: "+51999111224", SendState: "removing"},
		{ID: "other", EventID: future.ID, Phone: "+51999111225"},
	}); err != nil {
		t.Fatal(err)
	}

	payloads := make(chan map[string]string, 3)
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		payloads <- payload
		reply(w, 200, map[string]string{"id": payload["chatId"]})
	}))
	defer provider.Close()
	previous := wazendClient
	wazendClient = provider.Client()
	defer func() { wazendClient = previous }()
	t.Setenv("WAZEND_GENERAL_BASE_URL", provider.URL)
	t.Setenv("WAZEND_GENERAL_API_KEY", "test")
	t.Setenv("WAZEND_GENERAL_SESSION", "session")

	routes := s.routes()
	call := func(method, path string, u core.User, in any) *httptest.ResponseRecorder {
		token, err := s.sign(u, "password")
		if err != nil {
			t.Error(err)
		}
		body, _ := json.Marshal(in)
		r := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		return w
	}
	const campaignPath = "/events/past-event/message-campaigns"
	in := campaignInput{RequestID: uuid.NewString(), Kind: core.ThankYouCampaign, Text: "Gracias por acompañarnos.", Expected: 2}
	for _, tc := range []struct {
		method, path, kind string
		user               core.User
		status             int
	}{
		{http.MethodPost, "/events/future-event/message-campaigns", in.Kind, owner, 409},
		{http.MethodPost, campaignPath, "broadcast", owner, 409},
		{http.MethodPost, campaignPath, in.Kind, collaborator, 403},
		{http.MethodGet, "/events/past-event/conversations", "", owner, 404},
		{http.MethodGet, "/events/future-event/sent-messages/other", "", owner, 404},
		{http.MethodGet, "/events/past-event/sent-messages/other", "", owner, 404},
		{http.MethodPost, "/events/past-event/sent-messages/one", "", owner, 405},
		{http.MethodPost, "/events/past-event/conversations/one", "", owner, 409},
		{http.MethodPost, "/events/past-event/conversations/one/history", "", owner, 409},
	} {
		input := in
		input.Kind = tc.kind
		if w := call(tc.method, tc.path, tc.user, input); w.Code != tc.status {
			t.Fatalf("%s %s: got %d, want %d: %s", tc.method, tc.path, w.Code, tc.status, w.Body)
		}
	}

	results := make(chan int, 2)
	var requests sync.WaitGroup
	for _, text := range []string{in.Text, "Gracias por celebrar con nosotros."} {
		requests.Go(func() {
			input := in
			input.RequestID, input.Text = uuid.NewString(), text
			results <- call(http.MethodPost, campaignPath, owner, input).Code
		})
	}
	requests.Wait()
	if a, b := <-results, <-results; a+b != 202+409 || a == b {
		t.Fatalf("expected one accepted request and one conflict, got %d and %d", a, b)
	}

	for range 3 {
		s.processCampaignMessage(ctx)
	}
	if len(payloads) != 2 {
		t.Fatalf("expected one message per eligible guest, got %d", len(payloads))
	}
	w := call(http.MethodGet, campaignPath, owner, nil)
	var campaigns []core.MessageCampaign
	if err := json.Unmarshal(w.Body.Bytes(), &campaigns); err != nil || len(campaigns) != 1 || campaigns[0].Sent != 2 {
		t.Fatalf("incorrect campaign status: %s", w.Body)
	}
	chats := map[string]bool{}
	for range 2 {
		payload := <-payloads
		chats[payload["chatId"]] = true
		if !strings.HasSuffix(payload["text"], "\n"+campaigns[0].Text) || strings.Contains(payload["text"], "/rsvp/") {
			t.Fatalf("incorrect thank-you text: %s", payload["text"])
		}
	}
	if !chats["51999111222@c.us"] || !chats["51999111223@c.us"] {
		t.Fatalf("incorrect recipients: %v", chats)
	}
	const sentPath = "/events/past-event/sent-messages/one"
	if _, err := db.Collection("inboxMessages").InsertMany(ctx, []core.InboxMessage{
		{ID: "incoming", EventID: e.ID, GuestID: "one", Direction: "in", Delivery: "received"},
		{ID: "failed", EventID: e.ID, GuestID: "one", Direction: "out", Delivery: "failed"},
	}); err != nil {
		t.Fatal(err)
	}
	sent := call(http.MethodGet, sentPath, owner, nil)
	var history struct {
		Messages []core.InboxMessage `json:"messages"`
		HasMore  bool                `json:"hasMore"`
	}
	if err := json.Unmarshal(sent.Body.Bytes(), &history); err != nil || sent.Code != 200 ||
		len(history.Messages) != 2 || history.HasMore ||
		history.Messages[0].Text != campaigns[0].Text || history.Messages[1].Text != "Invitación original" {
		t.Fatalf("incorrect sent history: %d %s", sent.Code, sent.Body)
	}
	older := call(http.MethodGet, sentPath+"?before="+history.Messages[0].ID, owner, nil)
	if err := json.Unmarshal(older.Body.Bytes(), &history); err != nil || older.Code != 200 ||
		len(history.Messages) != 1 || history.Messages[0].Text != "Invitación original" {
		t.Fatalf("incorrect sent history cursor: %d %s", older.Code, older.Body)
	}
	if invalid := call(http.MethodGet, sentPath+"?before=incoming", owner, nil); invalid.Code != 400 {
		t.Fatalf("incoming message used as a sent cursor: %d %s", invalid.Code, invalid.Body)
	}
	in.Text = campaigns[0].Text
	if w := call(http.MethodPost, campaignPath, owner, in); w.Code != 202 {
		t.Fatalf("identical retry was rejected: %d %s", w.Code, w.Body)
	}
	s.processCampaignMessage(ctx)
	if len(payloads) != 0 {
		t.Fatal("retry sent another message")
	}
	if n, err := db.Collection("messageCampaigns").CountDocuments(ctx, bson.M{"eventId": e.ID}); err != nil || n != 1 {
		t.Fatalf("expected one persisted campaign, got %d: %v", n, err)
	}
}
