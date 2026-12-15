package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicconcierge"
	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

var askStaff = regexp.MustCompile(`(?i)\b(human[oa]|hablar con (una )?persona|asesor[a]?|operador[a]?|recepcionista|atenci[oó]n humana|hablar con alguien|hablar con el local|hablar con el equipo|recepci[oó]n)\b`)

const staffHint = "\nPara hablar con el equipo, escribí humano."
const welcome = "¡Hola! Soy el asistente de reservas. Escribí la fecha y cuántas personas son, por ejemplo: mañana 4. También podés usar día/mes, como 25/12 4."

func (b *whatsappBot) process(ctx context.Context, m publicwhatsapp.Message) error {
	now := b.now()
	chat, event := b.digest("chat", m.Guest), b.digest("event", m.ID)
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM whatsapp_events WHERE sent_at<$1", now.Add(-24*time.Hour).Unix()); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM whatsapp_chats WHERE last_message<$1", now.Add(-24*time.Hour).Unix()); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO whatsapp_events VALUES($1,$2) ON CONFLICT DO NOTHING", event, m.Sent.Unix())
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return nil
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO whatsapp_chats(chat_key,last_message) VALUES($1,$2) ON CONFLICT DO NOTHING", chat, m.Sent.Unix()); err != nil {
		return err
	}
	var human bool
	var last int64
	var selection string
	if err = tx.QueryRowContext(ctx, "SELECT human,last_message,selection FROM whatsapp_chats WHERE chat_key=$1 FOR UPDATE", chat).Scan(&human, &last, &selection); err != nil {
		return err
	}
	text := strings.TrimSpace(m.Text)
	var reply string
	switch {
	case m.Sent.Unix() < last:
		return tx.Commit()
	case m.Staff:
		human = true
		selection = ""
	case human && !strings.EqualFold(text, "bot"):
	// Staff already receive this thread. Never parse a booking in human mode.
	case askStaff.MatchString(text) || strings.EqualFold(text, "persona"):
		human = true
		selection = ""
		reply = "Dejo la conversación en manos del equipo. Escribí tu consulta acá mismo. Para volver al asistente, escribí bot."
	default:
		human = false
		if m.Sent.Unix()-last > 1800 {
			selection = ""
		}
		reply, selection, err = b.reservationReply(ctx, text, selection, hex.EncodeToString(event), now)
		if err != nil {
			return err
		}
		reply += staffHint
	}
	if _, err = tx.ExecContext(ctx, "UPDATE whatsapp_chats SET human=$2,last_message=$3,selection=$4 WHERE chat_key=$1", chat, human, m.Sent.Unix(), selection); err != nil {
		return err
	}
	if human {
		// Persist the pause even if Meta times out receiving the acknowledgement.
		if err := tx.Commit(); err != nil {
			return err
		}
		if reply != "" {
			return b.send(ctx, m.Guest, reply)
		}
		return nil
	}
	if reply != "" {
		if err = b.send(ctx, m.Guest, reply); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func bookingDate(s string, now time.Time) string {
	today := now.In(reservationLocation)
	switch strings.ToLower(s) {
	case "hoy":
		return today.Format(time.DateOnly)
	case "mañana", "manana":
		return today.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	if strings.Contains(s, "/") {
		d, err := time.Parse("2/1/2006", s+"/"+strconv.Itoa(today.Year()))
		if err != nil {
			return ""
		}
		if d.Format(time.DateOnly) < today.Format(time.DateOnly) {
			d, err = time.Parse("2/1/2006", s+"/"+strconv.Itoa(today.Year()+1))
			if err != nil {
				return ""
			}
		}
		return d.Format(time.DateOnly)
	}
	return s
}

func (b *whatsappBot) reservationReply(ctx context.Context, text, selection, event string, now time.Time) (string, string, error) {
	c := b.cfg
	unavailable := "Por ahora no tomamos reservas por acá."
	business, err := loadPublishedReservationBusiness(ctx, b.db, c.Business)
	if errors.Is(err, reservationUnavailable) {
		return unavailable, "", nil
	}
	if err != nil {
		return "", "", err
	}
	for _, branch := range business.Branches {
		if branch.Slug != c.Branch || branch.scope.venue != c.Venue {
			continue
		}
		svc, err := publishedReservations(b.db, branch.scope)
		if err != nil {
			return "", "", err
		}
		svc.publishedRevision = &reservationPublicationRevision{business: c.Business, branch: c.Branch, revision: branch.revision}
		catalog := reservationConciergeCatalog{svc, b.key, func() time.Time { return now }, true}
		return chatStep(ctx, catalog, c.Venue, branch, text, selection, event, now)
	}
	return unavailable, "", nil
}

// The selection holds only publication revision, date, party size and time.
// A name is accepted only in the guest's explicit final confirmation.
func chatStep(ctx context.Context, catalog reservationConciergeCatalog, venue string, branch publishedReservationBranch, text, selection, event string, now time.Time) (string, string, error) {
	f := strings.Fields(text)
	prev := strings.Fields(selection)
	if len(prev) > 0 && prev[0] != branch.Revision {
		return "Cambió la disponibilidad del local. " + welcome, "", nil
	}
	if len(prev) == 4 && len(f) >= 2 && strings.EqualFold(f[0], "confirmo") {
		in := publicwhatsapp.Intent("confirmo reserva " + prev[1] + " " + prev[3] + " " + prev[2] + " | " + strings.Join(f[1:], " "))
		if in.Kind != publicconcierge.BookingRequest {
			return "Revisá el nombre y volvé a confirmar.", selection, nil
		}
		in.EventID = event
		in.Venue = venue
		var reply whatsappReply
		err := (publicconcierge.Concierge{Catalog: catalog, Sink: &reply}).Handle(ctx, in)
		return string(reply), "", err
	}
	if len(prev) >= 3 && len(f) == 1 && strings.Contains(text, ":") {
		clock, err := time.Parse("15:04", text)
		if err != nil {
			return "Escribí el horario como 21:00.", selection, nil
		}
		when := clock.Format("15:04")
		n, _ := strconv.Atoi(prev[2])
		slots, err := catalog.Available(ctx, venue, prev[1], n)
		if err != nil && !errors.Is(err, publicconcierge.ErrUnavailable) && !errors.Is(err, publicconcierge.ErrClosed) {
			return "", "", err
		}
		found := false
		for _, slot := range slots {
			if slot.In(reservationLocation).Format("15:04") == when {
				found = true
				break
			}
		}
		if !found {
			return "Ese horario no está disponible. Elegí otro horario o consultá otra fecha.", strings.Join(prev[:3], " "), nil
		}
		return fmt.Sprintf("%s · %s a las %s · %s personas. %s\nPara pedir la mesa, escribí confirmo y tu nombre, por ejemplo: confirmo Ana Pérez.", branch.DisplayName, prev[1], when, prev[2], branch.Policy), strings.Join(prev[:3], " ") + " " + when, nil
	}
	if len(f) == 3 && (strings.EqualFold(f[2], "personas") || strings.EqualFold(f[2], "persona")) {
		f = f[:2]
	}
	if len(f) != 2 {
		return welcome, "", nil
	}
	day := bookingDate(f[0], now)
	n, err := strconv.Atoi(f[1])
	if err != nil || n < 1 || n > 12 {
		return welcome, "", nil
	}
	slots, err := catalog.Available(ctx, venue, day, n)
	if errors.Is(err, publicconcierge.ErrUnavailable) || errors.Is(err, publicconcierge.ErrClosed) {
		return "Revisá la fecha o probá con otro día.", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if len(slots) == 0 {
		return "No hay mesas para esa fecha y cantidad. Probá con otro día.", "", nil
	}
	var clocks []string
	for _, slot := range slots[:min(len(slots), 12)] {
		clocks = append(clocks, slot.In(reservationLocation).Format("15:04"))
	}
	return "Horarios disponibles: " + strings.Join(clocks, ", ") + ". Escribí el horario que preferís.", fmt.Sprintf("%s %s %d", branch.Revision, day, n), nil
}

type whatsappReply string

func (w *whatsappReply) Publish(_ context.Context, r publicconcierge.Reply) error {
	*w = whatsappReply(r.Text)
	return nil
}
