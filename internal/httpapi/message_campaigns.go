package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/lucast1574/thedate.now-back/internal/core"
	"github.com/lucast1574/thedate.now-back/internal/mongostore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type campaignInput struct {
	RequestID string    `json:"requestId"`
	Text      string    `json:"text"`
	Kind      string    `json:"kind"`
	StartAt   time.Time `json:"startAt"`
	TimeZone  string    `json:"timeZone"`
	Expected  int       `json:"expected"`
	Revision  int64     `json:"revision"`
}

func (s *server) messageCampaigns(w http.ResponseWriter, r *http.Request) {
	e, err := s.planningEvent(r)
	if err != nil || e.IsDemo || e.PaymentStatus != "paid" {
		bad(w, 404, "Evento no encontrado")
		return
	}
	repo := mongostore.MessageCampaigns{DB: s.db}
	if r.Method == http.MethodGet {
		list, err := campaignHistory(r.Context(), repo, e, time.Now())
		if err != nil {
			bad(w, 500, "No pudimos cargar los envíos grupales.")
			return
		}
		reply(w, 200, list)
		return
	}
	var in campaignInput
	if decode(r, &in) != nil || uuid.Validate(in.RequestID) != nil || in.Expected < 1 ||
		(in.Kind != "broadcast" && in.Kind != core.ThankYouCampaign && !campaignIncludesInvitation(in.Kind)) || utf8.RuneCountInString(in.Text) > 4000 {
		bad(w, 400, "Revisa el mensaje y sus destinatarios.")
		return
	}
	if !core.CampaignWindowOpen(in.Kind, e, time.Now()) {
		bad(w, 409, "Esta acción no está disponible.")
		return
	}
	u, _ := s.user(r)
	if in.Kind == core.ThankYouCampaign && u.ID != e.OwnerID && u.Role != "admin" {
		bad(w, 403, "Solo el propietario puede enviar el agradecimiento.")
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if campaignIncludesInvitation(in.Kind) && !currentDateNotice(e, in.Revision, in.StartAt, in.TimeZone) {
		bad(w, 409, "La fecha cambió. Revisa el evento antes de enviar el aviso.")
		return
	}
	if !campaignIncludesInvitation(in.Kind) && in.Text == "" {
		bad(w, 400, "Escribe un mensaje de hasta 4000 caracteres.")
		return
	}
	filter := bson.M{"eventId": e.ID, "sendState": bson.M{"$ne": "removing"}, "phone": bson.M{"$nin": bson.A{nil, ""}}}
	if campaignIncludesInvitation(in.Kind) {
		filter["sentAt"] = bson.M{"$ne": nil}
		in.Text = dateNoticeText(e)
		if in.Kind == "reminder" {
			in.Text = "Te recordamos que nuestra celebración será el " +
				guestEventDate(e.StartAt, e.TimeZone) + ". Abre tu invitación para ver los detalles."
		}
	}
	ctx := r.Context()
	id := messageIdentity(e.ID, "campaign:"+in.RequestID)
	switch in.Kind {
	case "date_change":
		id = dateNoticeID(e, in.Revision)
	case core.ThankYouCampaign:
		id = thankYouID(e.ID)
	}
	if existing, found, err := repo.Find(ctx, e.ID, id); err != nil {
		bad(w, 500, "No pudimos consultar el envío grupal.")
		return
	} else if found {
		replyCampaign(w, existing, in)
		return
	}
	if !inboxSendReady(wazendFor(e.Kind)) {
		bad(w, 503, "WhatsApp no está disponible.")
		return
	}
	if in.Kind == "date_change" && e.DateNoticePendingAt != nil {
		bad(w, 409, "El aviso de la nueva fecha se está preparando automáticamente.")
		return
	}
	cur, err := s.db.Collection("guests").Find(ctx, filter, options.Find().SetProjection(bson.M{"_id": 1}).SetLimit(10001))
	if err != nil {
		bad(w, 500, "No pudimos cargar los invitados.")
		return
	}
	defer cur.Close(ctx)
	var guests []core.Guest
	if err = cur.All(ctx, &guests); err != nil {
		bad(w, 500, "No pudimos cargar los invitados.")
		return
	}
	if len(guests) != in.Expected || len(guests) > 10000 {
		bad(w, 409, "La lista de destinatarios cambió. Revísala antes de enviar.")
		return
	}
	campaign := core.MessageCampaign{ID: id, EventID: e.ID, Sender: u.ID, Text: in.Text, Kind: in.Kind, CreatedAt: time.Now().UTC(), Pending: len(guests)}
	if campaignIncludesInvitation(in.Kind) {
		campaign.StartAt, campaign.TimeZone, campaign.Revision = e.StartAt, e.TimeZone, in.Revision
	}
	for _, g := range guests {
		campaign.Recipients = append(campaign.Recipients, core.CampaignRecipient{GuestID: g.ID, State: "pending"})
	}
	campaign, err = repo.Create(ctx, campaign)
	if err != nil {
		bad(w, 500, "No pudimos preparar el envío grupal.")
		return
	}
	replyCampaign(w, campaign, in)
}

func replyCampaign(w http.ResponseWriter, campaign core.MessageCampaign, in campaignInput) {
	if campaign.Kind != in.Kind || campaign.Text != in.Text {
		message := "Este envío ya está registrado con otro contenido."
		if in.Kind == core.ThankYouCampaign {
			message = "El agradecimiento de este evento ya está registrado."
		}
		bad(w, 409, message)
		return
	}
	reply(w, 202, campaign)
}

func campaignIncludesInvitation(kind string) bool {
	return kind == "date_change" || kind == "reminder"
}

func currentDateNotice(e core.Event, revision int64, start time.Time, zone string) bool {
	current := int64(0)
	if e.DateChange != nil {
		current = e.DateChange.Revision
	}
	return e.PublishedAt != nil && !e.StartAt.IsZero() && current == revision && start.Equal(e.StartAt) && zone == e.TimeZone
}

func dateNoticeID(e core.Event, revision int64) string {
	if e.RSVPRevision > 0 && revision == e.RSVPRevision {
		return messageIdentity(e.ID, fmt.Sprintf("reconfirmation:%d", revision))
	}
	return messageIdentity(e.ID, fmt.Sprintf("date-change:%d:%d:%s", revision, e.StartAt.UnixMilli(), e.TimeZone))
}

func dateNoticeText(e core.Event) string {
	if e.DateChange != nil && e.DateChange.LocationChanged {
		changed := "Cambió la ubicación de nuestra celebración."
		if e.DateChange.DateChanged {
			changed = "Cambiaron la fecha y la ubicación de nuestra celebración."
		}
		return changed + " Te esperamos el " + guestEventDate(e.StartAt, e.TimeZone) + ". Lugar: " + e.Location + ". Abre tu invitación actualizada para ver los detalles."
	}
	prefix := "Te esperamos el "
	if e.DateChange != nil {
		prefix = "La fecha de nuestra celebración cambió. " + prefix
	}
	return prefix + guestEventDate(e.StartAt, e.TimeZone) +
		". Abre tu invitación actualizada para ver los detalles."
}

func guestEventDate(start time.Time, zone string) string {
	location, err := time.LoadLocation(zone)
	if err != nil {
		location = time.UTC
	}
	local := start.In(location)
	months := [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	label := fmt.Sprintf("%d de %s de %d a las %s", local.Day(), months[local.Month()-1], local.Year(), local.Format("3:04 PM"))
	if zone != "" {
		label += " (" + zone + ")"
	}
	return label
}
