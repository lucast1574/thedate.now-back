package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"github.com/lucast1574/thedate.now-back/internal/testutil"
)

func TestSuccessfulDirectRepliesAttendOnlyEarlierMessages(t *testing.T) {
	ctx := context.Background()
	db := testutil.Mongo(t)
	s := &server{db: db, secret: []byte(strings.Repeat("x", 48))}
	user := core.User{ID: "owner", Email: "owner@example.test", Role: "organizer"}
	event := core.Event{ID: "event", Kind: "general", OwnerID: user.ID, PaymentStatus: "paid"}
	guest := core.Guest{ID: "guest", EventID: event.ID, Phone: "+51999111222"}
	for collection, doc := range map[string]any{"users": user, "events": event, "guests": guest} {
		if _, err := db.Collection(collection).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	repo := mongostore.Inbox{DB: db}
	putIncoming := func(id string) error {
		now := time.Now().UTC()
		_, err := repo.Put(ctx, core.InboxMessage{
			ID: id, EventID: event.ID, GuestID: guest.ID, Direction: "in", Text: "Hola",
			CreatedAt: now, ReceivedAt: now,
		})
		return err
	}
	if err := putIncoming("first"); err != nil {
		t.Fatal(err)
	}

	var attempts atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := attempts.Add(1)
		switch attempt {
		case 2:
			w.WriteHeader(400)
			return
		case 3:
			if err := putIncoming("during-send"); err != nil {
				t.Error(err)
			}
		}
		reply(w, 200, map[string]string{"id": fmt.Sprintf("sent-%d", attempt)})
	}))
	defer provider.Close()
	previous := wazendClient
	wazendClient = provider.Client()
	defer func() { wazendClient = previous }()
	t.Setenv("WAZEND_GENERAL_BASE_URL", provider.URL)
	t.Setenv("WAZEND_GENERAL_API_KEY", "test")
	t.Setenv("WAZEND_GENERAL_SESSION", "session")

	expectState := func(pending, unread bool) {
		t.Helper()
		rows, err := repo.Conversations(ctx, event.ID)
		if err != nil || len(rows) != 1 || rows[0].Pending != pending || rows[0].Unread != unread {
			t.Fatalf("want pending=%v unread=%v, got %+v: %v", pending, unread, rows, err)
		}
	}
	token, _ := s.sign(user, "password")
	send := func(id, delivery string) {
		t.Helper()
		body := fmt.Sprintf(`{"requestId":%q,"text":"Hola, gracias"}`, id)
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.SetPathValue("id", event.ID)
		r.SetPathValue("guestId", guest.ID)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.replyConversation(w, r)
		var result core.InboxMessage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Delivery != delivery {
			t.Fatalf("want delivery=%s, got %d %s", delivery, w.Code, w.Body.String())
		}
	}

	_, err := s.sendGuestText(ctx, event, guest, wazendFor(event.Kind), "broadcast", user.ID, "Aviso general", inboxSendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	expectState(true, true)
	send(uuid.NewString(), "failed")
	expectState(true, true)
	send(uuid.NewString(), "sent")
	expectState(true, true)

	lastReply := uuid.NewString()
	send(lastReply, "sent")
	expectState(false, false)
	reopen := false
	if err := repo.Mark(ctx, event.ID, guest.ID, "during-send", &reopen); err != nil {
		t.Fatal(err)
	}
	send(lastReply, "sent")
	expectState(true, false)
	if attempts.Load() != 4 {
		t.Fatal("the retry should not send to WhatsApp again")
	}
	send(uuid.NewString(), "sent")
	expectState(false, false)
}
