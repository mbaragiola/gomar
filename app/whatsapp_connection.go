package main

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

type connectionNumber struct {
	binding               []byte
	test, offline, notice bool
}

func (b *whatsappBot) number() connectionNumber {
	kind := "binding"
	if b.cfg.TestNumber {
		kind = "test-binding"
	}
	return connectionNumber{b.digest(kind, b.cfg.Venue), b.cfg.TestNumber, b.cfg.ConnectionOffline, b.cfg.PrivacyNoticeChecked}
}

type connectionView struct {
	mcpclient.Connection
	Action  string `json:"action"`
	Code    string `json:"code"`
	binding []byte
	phase   string
}

const readyVenue = `EXISTS(SELECT 1 FROM reservation_venues v JOIN reservation_public_branches p ON p.outlet_id=v.outlet_id AND p.venue=v.slug
 JOIN entities e ON e.id=o.entity_id WHERE v.outlet_id=o.id AND o.active AND e.active AND v.enabled AND p.enabled
 AND EXISTS(SELECT 1 FROM reservation_tables t WHERE t.outlet_id=o.id)
 AND EXISTS(SELECT 1 FROM reservation_slots s WHERE s.outlet_id=o.id AND s.start_at>$2))`

func readConnection(ctx context.Context, q sqlQueryRower, outlet int64, n connectionNumber, now time.Time) (connectionView, error) {
	var v connectionView
	var ready, inbound, delivered, echoed, silent bool
	var receipt string
	err := q.QueryRowContext(ctx, `SELECT `+readyVenue+`,coalesce(c.phase,''),c.binding,coalesce(c.changed,0),coalesce(c.code,''),c.attempt IS NOT NULL,
 coalesce(r.state,''),coalesce(c.echoed,false),coalesce(c.silent,false)
 FROM outlets o LEFT JOIN whatsapp_connection c ON c.outlet=o.record_id
 LEFT JOIN whatsapp_receipts r ON r.attempt=c.attempt AND r.outlet=c.outlet WHERE o.id=$1`, outlet, now.UTC().Format(time.RFC3339)).Scan(&ready, &v.phase, &v.binding, &v.Checked, &v.Code, &inbound, &receipt, &echoed, &silent)
	if err != nil {
		return v, err
	}
	v.Test = n.test
	delivered = receipt == "delivered" || receipt == "read"
	set := func(state, next, action string) { v.State = state; v.Next = next; v.Action = action }
	if v.phase != "test" || !bytes.Equal(v.binding, n.binding) || now.Unix()-v.Checked >= 900 {
		v.Code = ""
	}
	switch {
	case v.phase == "pause" && (n.offline || !n.notice || len(n.binding) == 0):
		set("Pausado", "Equipo técnico · Revisá la conexión antes de repetir la prueba.", "")
	case !ready:
		set("Falta configurar reservas", "Administración · Publicá el local con mesas y horarios disponibles.", "")
	case v.phase == "pause" && !n.offline && n.notice && len(n.binding) > 0:
		set("Pausado", "Administración · Repetí la prueba antes de volver a activar.", "test")
	case n.offline || len(v.binding) > 0 && !bytes.Equal(v.binding, n.binding):
		set("Necesita atención", "Equipo técnico · Revisá la conexión y la asignación del número.", "")
		if !n.offline && n.notice && len(n.binding) > 0 {
			set("Necesita atención", "Administración · Cambió el número. Repetí la prueba.", "test")
		}
	case len(n.binding) == 0 && v.phase == "review":
		set("En revisión", "Equipo técnico · Confirmá la vinculación y descartá una asignación duplicada.", "cancel")
	case len(n.binding) == 0:
		set("Conectá el teléfono", "Administración · Coordiná con soporte la vinculación oficial de Meta y confirmá cuando termines.", "review")
	case !n.notice:
		set("En revisión", "Equipo técnico · Verificá el aviso de privacidad del local.", "")
	case v.phase == "active" && !n.test:
		set("Activo", "Equipo del local · Atendé las consultas desde el teléfono.", "pause")
	case v.Code == "" || receipt == "failed":
		set("Probá una conversación", "Administración · Prepará una prueba con otro teléfono.", "test")
	case !inbound:
		set("Probá una conversación", "Administración · Desde otro teléfono enviá el código al local dentro de los 15 minutos.", "cancel")
	case !delivered:
		set("En revisión", "Equipo técnico · Comprobá la entrega de la respuesta de prueba.", "cancel")
	case !echoed:
		set("Probá una conversación", "Equipo del local · Respondé desde WhatsApp Business en ese chat.", "cancel")
	case !silent:
		set("Probá una conversación", "Administración · Desde el otro teléfono enviá hola y comprobá que el asistente no responda.", "cancel")
	case n.test:
		set("En revisión", "Equipo técnico · Prueba completa. Vinculá el número real y repetí la prueba.", "cancel")
	default:
		set("Probá una conversación", "Administración · Prueba completa. Aprobá la activación para recibir consultas.", "active")
	}
	if v.phase == "active" {
		v.Action = "pause"
	}
	return v, nil
}

func (a *app) connection(r *http.Request, tx *sql.Tx, m entityMembership, body []byte) (int, any, error) {
	ctx := r.Context()
	outlet, err := pathID(r, "outlet")
	if err != nil {
		return 0, nil, err
	}
	if err = requireReservationStaff(ctx, tx, m, outlet); err != nil {
		return 0, nil, err
	}
	if r.Method == "PUT" {
		if err = lockPostgresOutlet(ctx, tx, outlet); err != nil {
			return 0, nil, err
		}
	}
	opts, _, err := a.whatsappOptionsFor(r, tx, outlet)
	if err != nil {
		return 0, nil, err
	}
	now := time.Now()
	v, err := readConnection(ctx, tx, outlet, opts.number, now)
	if err != nil {
		return 0, nil, err
	}
	if r.Method == "PUT" {
		var in struct{ Action, Code string }
		if decodeJSON(body, &in) != nil || in.Action == "" || in.Action != v.Action || (in.Action == "active" && in.Code != v.Code) {
			return 0, nil, badInput
		}
		code := ""
		if in.Action == "test" {
			if opts.number.offline || !opts.number.notice || len(opts.number.binding) == 0 {
				return 0, nil, badInput
			}
			token, err := newWhatsAppClaimToken()
			if err != nil {
				return 0, nil, err
			}
			code = "prueba-" + token[:12]
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO whatsapp_connection(outlet,binding,phase,changed,code,author)
 SELECT o.record_id,$2,$3,$4,$5,u.record_id FROM outlets o,users u WHERE o.id=$1 AND u.id=$6
 ON CONFLICT(outlet) DO UPDATE SET phase=excluded.phase,binding=excluded.binding,changed=excluded.changed,code=excluded.code,
 author=excluded.author,attempt=NULL,chat=NULL,echoed=false,silent=false`, outlet, opts.number.binding, in.Action, now.Unix(), code, m.userID)
		if err != nil {
			return 0, nil, err
		}
		v, err = readConnection(ctx, tx, outlet, opts.number, now)
	}
	return 200, v, err
}

// Only the numbered branch that passed the controlled test can enter guest chat.
func (b *whatsappBot) connectedMessage(ctx context.Context, m publicwhatsapp.Message) error {
	n := b.number()
	if n.offline || !n.notice {
		return nil
	}
	now := b.now()
	var phase, code string
	var changed int64
	var chat []byte
	err := b.db.QueryRowContext(ctx, `SELECT c.phase,c.code,c.changed,c.chat FROM whatsapp_connection c JOIN outlets o ON o.record_id=c.outlet
 JOIN reservation_public_branches p ON p.outlet_id=o.id WHERE c.binding=$1 AND `+readyVenue+` AND p.business_slug=$3 AND p.slug=$4 AND p.venue=$5`, n.binding, now.UTC().Format(time.RFC3339), b.cfg.Business, b.cfg.Branch, b.cfg.Venue).Scan(&phase, &code, &changed, &chat)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if m.Sent.Unix() < changed {
		return nil
	}
	if phase == "active" && !n.test {
		return b.process(ctx, m)
	}
	if phase != "test" || now.Unix()-changed >= 900 {
		return nil
	}
	guest := b.digest("chat", m.Guest)
	if chat == nil && !m.Staff && code != "" && strings.TrimSpace(m.Text) == code {
		event := b.digest("event", m.ID)
		result, err := b.db.ExecContext(ctx, `UPDATE whatsapp_connection SET attempt=$1,chat=$2 WHERE binding=$3 AND code=$4 AND attempt IS NULL`, event, guest, n.binding, code)
		if err != nil {
			return err
		}
		if count, _ := result.RowsAffected(); count == 1 {
			return b.sendReply(ctx, event, m.Guest, "Recibimos la prueba. Esperá la respuesta del equipo del local.")
		}
		return nil
	}
	if !bytes.Equal(guest, chat) {
		return nil
	}
	if m.Staff {
		if err = b.process(ctx, m); err != nil {
			return err
		}
		_, err = b.db.ExecContext(ctx, `UPDATE whatsapp_connection SET echoed=true WHERE binding=$1 AND chat=$2 AND code=$3 AND EXISTS(SELECT 1 FROM whatsapp_chats WHERE chat_key=$2 AND human)`, n.binding, chat, code)
	} else if strings.EqualFold(strings.TrimSpace(m.Text), "hola") {
		_, err = b.db.ExecContext(ctx, `UPDATE whatsapp_connection SET silent=true WHERE binding=$1 AND chat=$2 AND code=$3 AND echoed AND EXISTS(SELECT 1 FROM whatsapp_chats WHERE chat_key=$2 AND human AND last_message<=$4)`, n.binding, chat, code, m.Sent.Unix())
	}
	return err
}
