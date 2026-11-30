package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lucast1574/thedate.now-back/internal/core"
)

var wazendClient = &http.Client{Timeout: 20 * time.Second}

func eventMessage(e core.Event, g core.Guest) map[string]any {
	e = core.PublishedEvent(e)
	host, _ := core.InvitationHost(e.Kind, e.Slug)
	text := core.InvitationMessage(e.InvitationMessage, "https://"+host+guestInvitationPath(g)) + "\n\n" + invitationBrand(e.Kind) + " · " + e.Title + "\nPuedes escribirnos por este mismo WhatsApp."
	if !e.StartAt.IsZero() {
		text += "\nFecha: " + guestEventDate(e.StartAt, e.TimeZone)
	}
	text += invitationAdmissionText(e)
	return map[string]any{"session": wazendFor(e.Kind).Session, "chatId": strings.TrimPrefix(g.Phone, "+") + "@c.us", "text": text, "linkPreview": true, "linkPreviewHighQuality": true}
}

func invitationAdmissionText(e core.Event) string {
	if e.Kind == "general" && e.Admission != nil && e.Admission.Enabled {
		a := e.Admission
		basis := "por persona"
		if a.Basis == "group" {
			basis = "por invitación"
		}
		return fmt.Sprintf("\n\nCosto: %d.%02d %s %s\n%s\nEnvía la foto del comprobante a este mismo WhatsApp.", a.AmountCents/100, a.AmountCents%100, a.Currency, basis, a.Instructions)
	}
	return ""
}

const invitationPollQuestion = "¿Nos acompañas?"

func invitationPoll(e core.Event, g core.Guest) map[string]any {
	return attendancePoll(e, g, invitationPollQuestion)
}

func attendanceChoices(e core.Event) []string {
	if core.MaybeAllowed(e) {
		return []string{"Sí", "No", "Tal vez"}
	}
	return []string{"Sí", "No"}
}

func attendancePoll(e core.Event, g core.Guest, question string) map[string]any {
	return map[string]any{"session": wazendFor(e.Kind).Session, "chatId": strings.TrimPrefix(g.Phone, "+") + "@c.us", "poll": map[string]any{"name": question, "options": attendanceChoices(e), "multipleAnswers": false}}
}

func extractMessageID(raw []byte) string {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	if id, ok := obj["id"].(string); ok {
		return wazendMessageID(id)
	}
	if id, ok := obj["id"].(map[string]any); ok {
		if serial, ok := id["_serialized"].(string); ok {
			return wazendMessageID(serial)
		}
		if value, ok := id["id"].(string); ok {
			return wazendMessageID(value)
		}
	}
	if key, ok := obj["key"].(map[string]any); ok {
		if id, ok := key["id"].(string); ok {
			return wazendMessageID(id)
		}
	}
	return ""
}
