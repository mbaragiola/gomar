package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

const bookingConsent = "Para gestionar tu reserva, vamos a vincular este chat de WhatsApp con tu reserva en {restaurante}. Guardamos ese vínculo hasta 90 días después de la fecha de la reserva y después lo borramos. Si no querés que lo guardemos, escribí BAJA y lo eliminamos."

type bookingThread struct {
	bot   *whatsappBot
	guest string
	sent  time.Time
}

func bookingExpiry(start time.Time) time.Time {
	d := start.In(reservationLocation)
	return time.Date(d.Year(), d.Month(), d.Day()+90, 0, 0, 0, 0, reservationLocation)
}

func (t bookingThread) link(ctx context.Context, tx *sql.Tx, id string, start time.Time) error {
	b := t.bot
	cipher, err := b.queueCipher()
	if err != nil {
		return err
	}
	chat := b.digest("chat", t.guest)
	// Serialize against BAJA even when an older confirmation is still queued.
	var cutoff int64
	if err = tx.QueryRowContext(ctx, "SELECT opted_out_at FROM whatsapp_chats WHERE chat_key=$1 FOR UPDATE", chat).Scan(&cutoff); err != nil {
		return err
	}
	if cutoff >= t.sent.Unix() {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO whatsapp_booking_links(reservation,binding,chat,recipient,inbound,expires)
 VALUES($1,$2,$3,$4,$5,$6)`, id, b.number().binding, chat, cipher.Seal(nil, nil, []byte(t.guest), []byte(id)), t.sent.Unix(), bookingExpiry(start).Unix())
	return err
}

func isOptOut(m publicwhatsapp.Message) bool {
	return !m.Staff && strings.EqualFold(strings.TrimSpace(m.Text), "baja")
}

func (b *whatsappBot) recordGuest(ctx context.Context, tx *sql.Tx, m publicwhatsapp.Message) error {
	chat := b.digest("chat", m.Guest)
	if isOptOut(m) {
		_, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_chats(chat_key,last_message,opted_out_at) VALUES($1,$2,$2)
 ON CONFLICT(chat_key) DO UPDATE SET opted_out_at=greatest(whatsapp_chats.opted_out_at,$2),
 last_message=greatest(whatsapp_chats.last_message,$2),selection='',state_version=whatsapp_chats.state_version+1`, chat, m.Sent.Unix())
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM whatsapp_booking_links WHERE chat=$1", chat)
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE whatsapp_booking_links SET inbound=greatest(inbound,$2),revision=revision+1 WHERE chat=$1", chat, m.Sent.Unix())
	return err
}

func (a *app) pruneBookingLinks(ctx context.Context, now time.Time) error {
	_, err := a.db.ExecContext(ctx, "DELETE FROM whatsapp_booking_links WHERE expires<=$1", now.Unix())
	return err
}

type bookingNotice struct {
	Text                string `json:"text"`
	Status              string `json:"status"`
	Review              string `json:"review"`
	bot                 *whatsappBot
	recipient, decision string
	attempt             []byte
	inbound             int64
}

func eligibleReply(now time.Time, inbound int64) bool {
	// Leave room for the five-second provider timeout.
	return inbound > 0 && inbound <= now.Unix() && now.Unix()-inbound < 86400-10
}

func (a *app) previewNotice(r *http.Request, tx *sql.Tx, outlet int64, _ []byte) (int, any, error) {
	v, err := a.readNotice(r, tx, outlet)
	return 200, v, err
}

func (a *app) readNotice(r *http.Request, tx *sql.Tx, outlet int64) (bookingNotice, error) {
	var v bookingNotice
	ctx := r.Context()
	id := r.PathValue("id")
	if !reservationID.MatchString(id) {
		return v, reservationMissing
	}
	var name, start string
	var size int
	err := tx.QueryRowContext(ctx, `SELECT r.status,r.start_at,r.party_size,v.display_name FROM reservation_requests r
 JOIN reservation_venues v ON v.outlet_id=r.outlet_id WHERE r.outlet_id=$1 AND r.id=$2`, outlet, id).Scan(&v.decision, &start, &size, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return v, reservationMissing
	}
	if err != nil {
		return v, err
	}
	label := map[string]string{"confirmed": "confirmada", "cancelled": "cancelada"}[v.decision]
	if label == "" {
		return v, reservationUnavailable
	}
	at, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return v, err
	}
	v.Text = fmt.Sprintf("Tu reserva en %s para el %s a las %s (%d personas) está %s.", name, at.In(reservationLocation).Format("02/01/2006"), at.In(reservationLocation).Format("15:04"), size, label)
	v.Status = "No hay un chat habilitado. Pedile al cliente que escriba primero y respondé desde el teléfono."
	opts, _, err := a.whatsappOptionsFor(r, tx, outlet)
	if err != nil {
		return v, err
	}
	b := opts.bot
	if b == nil || opts.number.test || opts.number.offline || !opts.number.notice {
		return v, nil
	}
	var encrypted []byte
	var revision int64
	var decision, state string
	now := b.now()
	err = tx.QueryRowContext(ctx, `SELECT l.recipient,l.inbound,l.revision,coalesce(l.decision,''),coalesce(d.state,'unknown')
 FROM whatsapp_booking_links l JOIN whatsapp_connection c ON c.binding=l.binding AND c.phase='active'
 JOIN outlets o ON o.record_id=c.outlet JOIN reservation_public_branches p ON p.outlet_id=o.id
 JOIN reservation_venues v ON v.outlet_id=o.id AND v.enabled AND v.slug=p.venue
 LEFT JOIN whatsapp_receipts d ON d.attempt=l.attempt
 WHERE l.reservation=$1 AND o.id=$2 AND l.binding=$3 AND l.expires>$4 AND p.enabled AND p.business_slug=$5 AND p.slug=$6 AND p.venue=$7
 FOR UPDATE OF l`, id, outlet, opts.number.binding, now.Unix(), b.cfg.Business, b.cfg.Branch, b.cfg.Venue).Scan(&encrypted, &v.inbound, &revision, &decision, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if decision == v.decision {
		v.Status = map[string]string{"failed": "No se pudo entregar. Revisá el chat en el teléfono.", "accepted": "WhatsApp aceptó el aviso.", "delivered": "Aviso entregado.", "read": "Aviso leído.", "unknown": "Entrega sin confirmar. Revisá el chat en el teléfono."}[state]
		return v, nil
	}
	if !eligibleReply(now, v.inbound) {
		v.Status = "Fuera del plazo de 24 horas. Pedile al cliente que escriba primero. No enviamos avisos pagos."
		return v, nil
	}
	cipher, err := b.queueCipher()
	if err != nil {
		return v, err
	}
	guest, err := cipher.Open(nil, nil, encrypted, []byte(id))
	if err != nil {
		return v, err
	}
	v.bot = b
	v.recipient = string(guest)
	v.attempt = b.digest("booking-notice", id+v.decision)
	v.Review = hex.EncodeToString(b.digest("booking-review", fmt.Sprintf("%s:%d:%d:%s", id, v.inbound, revision, v.Text)))
	v.Status = ""
	return v, nil
}

// Reserve a single delivery before calling Meta. A lost response cannot
// turn a second click into a second send, even after receipts expire.
func (a *app) approveNotice(w http.ResponseWriter, r *http.Request, u user) error {
	w.Header().Set("Cache-Control", "no-store")
	body, err := readJSONBody(w, r)
	if err != nil {
		return err
	}
	var in struct {
		Review string `json:"review"`
	}
	if decodeJSON(body, &in) != nil || in.Review == "" {
		return badInput
	}
	entity, err := pathID(r, "entity")
	if err != nil {
		return err
	}
	outlet, err := pathID(r, "outlet")
	if err != nil {
		return err
	}
	tx, err := a.beginEmployeeCheckedWrite(r, u)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ctx := r.Context()
	initial, err := scopedMembership(tx, u.id, entity, "")
	if err != nil {
		return err
	}
	if err = requireReservationStaff(ctx, tx, initial, outlet); err != nil {
		return err
	}
	if err = lockPostgresOutlet(ctx, tx, outlet); errors.Is(err, sql.ErrNoRows) {
		return missingOutlet
	} else if err != nil {
		return err
	}
	m, err := scopedMembership(tx, u.id, entity, "")
	if err != nil {
		return err
	}
	if err = requireReservationStaff(ctx, tx, m, outlet); err != nil {
		return err
	}
	v, err := a.readNotice(r, tx, outlet)
	if err != nil {
		return err
	}
	if v.Review != in.Review {
		return reservationUnavailable
	}
	b := v.bot
	_, err = tx.ExecContext(ctx, "UPDATE whatsapp_booking_links SET decision=$1,attempt=$2 WHERE reservation=$3", v.decision, v.attempt, r.PathValue("id"))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO whatsapp_receipts(attempt,outlet,recipient,started)
 SELECT $1,record_id,$2,$3 FROM outlets WHERE id=$4`, v.attempt, b.digest("recipient", v.recipient), b.now().Unix(), outlet)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if eligibleReply(b.now(), v.inbound) {
		_ = b.dispatchReply(ctx, v.attempt, v.recipient, v.Text)
	}
	jsonResponse(w, 200, map[string]bool{"reviewed": true})
	return nil
}
