package httpapi

import (
	"strings"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
)

func invitationPollHistoryText(question string, choices []string) string {
	return "Encuesta de asistencia\n" + question + "\n\n- " + strings.Join(choices, "\n- ")
}

func initialInvitationMessages(guest core.Guest) []core.InboxMessage {
	text, poll := guest.InitialInvitationText, guest.InitialInvitationPoll
	if text == nil && guest.InvitationTextMessageID != "" {
		if guest.SentAt != nil {
			text = &core.InvitationMessageSnapshot{Text: "Mensaje de invitación enviado por WhatsApp. El texto original no está disponible.", SentAt: *guest.SentAt}
		} else if guest.SendStartedAt != nil {
			text = &core.InvitationMessageSnapshot{Text: "Mensaje de invitación enviado por WhatsApp. El texto original no está disponible.", SentAt: *guest.SendStartedAt}
		}
	}
	if poll == nil && guest.SentAt != nil && (guest.InitialInvitationPollID != "" || guest.InvitationMessageID != "") {
		poll = &core.InvitationMessageSnapshot{Text: "Encuesta de asistencia enviada por WhatsApp. Las opciones originales no están disponibles.", SentAt: *guest.SentAt}
	}
	var messages []core.InboxMessage
	if poll != nil {
		entry := initialInvitationEntry(guest, "poll", *poll)
		entry.Text += "\n\nRespuesta actual registrada: " + invitationResponseLabel(guest.Response)
		messages = append(messages, entry)
	}
	if text != nil {
		entry := initialInvitationEntry(guest, "text", *text)
		if poll != nil && entry.CreatedAt.Equal(poll.SentAt) {
			entry.CreatedAt = entry.CreatedAt.Add(-time.Millisecond)
		}
		messages = append(messages, entry)
	}
	return messages
}

func invitationResponseLabel(choice string) string {
	switch choice {
	case "going":
		return "Sí"
	case "not_going":
		return "No"
	case "maybe":
		return "Tal vez"
	default:
		return "Pendiente"
	}
}

func initialInvitationEntry(guest core.Guest, part string, item core.InvitationMessageSnapshot) core.InboxMessage {
	return core.InboxMessage{
		ID:      messageIdentity(guest.EventID, guest.ID+":initial-invitation:"+part),
		EventID: guest.EventID, GuestID: guest.ID, Direction: "out",
		Text: item.Text, CreatedAt: item.SentAt, Delivery: "sent", Automation: "invitation",
	}
}
