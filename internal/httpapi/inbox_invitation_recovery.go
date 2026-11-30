package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
)

type storedWhatsAppPoll struct {
	Name    string          `json:"name"`
	Options json.RawMessage `json:"options"`
}

func (p *storedWhatsAppPoll) historyText() string {
	if p == nil || strings.TrimSpace(p.Name) == "" {
		return ""
	}
	var labels []string
	if json.Unmarshal(p.Options, &labels) != nil {
		var options []struct {
			Name string `json:"optionName"`
		}
		if json.Unmarshal(p.Options, &options) != nil {
			return ""
		}
		labels = nil
		for _, option := range options {
			labels = append(labels, option.Name)
		}
	}
	if len(labels) < 2 {
		return ""
	}
	for _, label := range labels {
		if strings.TrimSpace(label) == "" {
			return ""
		}
	}
	return invitationPollHistoryText(p.Name, labels)
}

type storedWhatsAppInvitation struct {
	ID        string              `json:"id"`
	Body      string              `json:"body"`
	FromMe    bool                `json:"fromMe"`
	Timestamp float64             `json:"timestamp"`
	Poll      *storedWhatsAppPoll `json:"poll"`
	Data      struct {
		Message struct {
			Poll   *storedWhatsAppPoll `json:"pollCreationMessage"`
			PollV2 *storedWhatsAppPoll `json:"pollCreationMessageV2"`
			PollV3 *storedWhatsAppPoll `json:"pollCreationMessageV3"`
		} `json:"message"`
	} `json:"_data"`
}

func (m storedWhatsAppInvitation) content(poll bool) string {
	if !poll {
		return m.Body
	}
	for _, candidate := range []*storedWhatsAppPoll{m.Poll, m.Data.Message.Poll, m.Data.Message.PollV2, m.Data.Message.PollV3} {
		if text := candidate.historyText(); text != "" {
			return text
		}
	}
	return ""
}

func recoverInvitationPart(ctx context.Context, messagesURL, chatID, key, id string, fallback time.Time, poll bool) *core.InvitationMessageSnapshot {
	id = wazendMessageID(id)
	if id == "" {
		return nil
	}
	messageID := "true_" + chatID + "_" + id
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, messagesURL+"/"+url.PathEscape(messageID)+"?downloadMedia=false", nil)
	if err != nil {
		return nil
	}
	request.Header.Set("X-Api-Key", key)
	response, err := wazendClient.Do(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	var message storedWhatsAppInvitation
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 128<<10)).Decode(&message) != nil ||
		!message.FromMe || wazendMessageID(message.ID) != id {
		return nil
	}
	text := message.content(poll)
	if strings.TrimSpace(text) == "" || len(text) > 20000 {
		return nil
	}
	sentAt := time.Unix(int64(message.Timestamp), 0).UTC()
	if message.Timestamp <= 0 || sentAt.After(fallback.Add(time.Minute)) {
		sentAt = fallback
	}
	return &core.InvitationMessageSnapshot{Text: text, SentAt: sentAt}
}

func (s *server) recoverInitialInvitation(ctx context.Context, guest core.Guest, messagesURL, chatID, key string) {
	if guest.SentAt == nil {
		return
	}
	pollID := guest.InitialInvitationPollID
	if pollID == "" && guest.PollSentAt == nil {
		pollID = guest.InvitationMessageID
	}
	textID := guest.InvitationTextMessageID
	if guest.InitialInvitationText != nil {
		textID = ""
	}
	if guest.InitialInvitationPoll != nil {
		pollID = ""
	}
	if textID == "" && pollID == "" {
		return
	}

	repo := mongostore.Inbox{DB: s.db}
	claimed, err := repo.ClaimInvitationRecovery(ctx, guest, time.Now().UTC())
	if err != nil || !claimed {
		return
	}
	lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	text := recoverInvitationPart(lookup, messagesURL, chatID, key, textID, *guest.SentAt, false)
	poll := recoverInvitationPart(lookup, messagesURL, chatID, key, pollID, *guest.SentAt, true)
	repo.SaveRecoveredInvitation(ctx, guest, text, poll)
}
