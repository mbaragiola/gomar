package main

import (
	"context"
	"crypto/rand"
	"database/sql"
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

var askPerson = regexp.MustCompile(`(?i)\b(persona real|persona de verdad|alguien real|ser humano|un empleado|una empleada|encargad[oa]|atenci[oó]n personal|quiero (una )?persona|pas[aá]me con alguien|no quiero (un |el )?bot|hablar con (un |una )?agente)\b`)

var askStaff = regexp.MustCompile(`(?i)\b(human[oa]|hablar con (una )?persona|asesor[a]?|operador[a]?|recepcionista|atenci[oó]n humana|hablar con alguien|hablar con el local|hablar con el equipo|recepci[oó]n)\b`)

const staffHint = "\n0 · Hablar con una persona"
const welcome = "¡Hola! Soy el asistente de reservas. Respondé con un número.\n1 · Reservar una mesa\n2 · Ver la política de cancelación"
const dayPrompt = "¿Para cuándo?\n1 · Hoy\n2 · Mañana\n3 · Otra fecha"
const sizePrompt = "¿Cuántas personas son? Escribí un número del 1 al 12."

const defaultWhatsAppEventLease = 30 * time.Second

var errWhatsAppEventInProgress = errors.New("whatsapp event processing in progress")

func (b *whatsappBot) eventLeaseTTL() time.Duration {
	if b.eventLease > 0 {
		return b.eventLease
	}
	return defaultWhatsAppEventLease
}

func newWhatsAppClaimToken() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func (b *whatsappBot) releaseEventClaim(event []byte, claimToken string) {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = b.db.ExecContext(cleanupCtx, "DELETE FROM whatsapp_events WHERE event_key=$1 AND state='processing' AND claim_token=$2", event, claimToken)
}

func (b *whatsappBot) completeEventClaim(ctx context.Context, event []byte, claimToken string) error {
	_, err := b.db.ExecContext(ctx, "UPDATE whatsapp_events SET state='completed', claim_token='', lease_until=0 WHERE event_key=$1 AND claim_token=$2", event, claimToken)
	return err
}

func (b *whatsappBot) claimEvent(ctx context.Context, tx sessionStore, event []byte, sent int64, claimToken string, now time.Time) (bool, error) {
	result, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_events(event_key,sent_at,state,claim_token,lease_until)
		VALUES($1,$2,'processing',$3,$4)
		ON CONFLICT (event_key) DO UPDATE
			SET sent_at = EXCLUDED.sent_at,
				state = 'processing',
				claim_token = EXCLUDED.claim_token,
				lease_until = EXCLUDED.lease_until
		WHERE whatsapp_events.state = 'processing' AND whatsapp_events.lease_until <= $5`,
		event, sent, claimToken, now.Add(b.eventLeaseTTL()).Unix(), now.Unix())
	if err != nil {
		return false, err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		var existingState string
		if err := tx.QueryRowContext(ctx, "SELECT state FROM whatsapp_events WHERE event_key=$1", event).Scan(&existingState); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, errWhatsAppEventInProgress
			}
			return false, err
		}
		if existingState == "completed" {
			return false, nil
		}
		// Active processing lease: return a retryable error (HTTP 503) so a sender
		// that stops on 2xx retries if the owning worker crashes before completion.
		return false, errWhatsAppEventInProgress
	}
	return true, nil
}

func (b *whatsappBot) process(ctx context.Context, m publicwhatsapp.Message) error {
	sent := m.Sent.Unix()
	chat, event := b.digest("chat", m.Guest), b.digest("event", m.ID)
	claimToken, err := newWhatsAppClaimToken()
	if err != nil {
		return err
	}
	if !m.Staff {
		unlock := b.lockChat(hex.EncodeToString(chat))
		defer unlock()
	}

	cutoff := b.now().Add(-24 * time.Hour).Unix()

	text := strings.TrimSpace(m.Text)
	handoff := text == "0" || askPerson.MatchString(text) || askStaff.MatchString(text) || strings.EqualFold(text, "persona")
	isResume := strings.EqualFold(text, "bot")

	// Phase 1: Atomically claim event_key across all instances with a recoverable processing lease,
	// prune expired rows, and read (or fast-path commit) whatsapp_chats before any external HTTP call.
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM whatsapp_events WHERE sent_at<$1", cutoff); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM whatsapp_chats WHERE last_message<$1", cutoff); err != nil {
		return err
	}
	now := b.now()
	claimed, err := b.claimEvent(ctx, tx, event, sent, claimToken, now)
	if err != nil || !claimed {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO whatsapp_chats(chat_key) VALUES($1) ON CONFLICT DO NOTHING", chat); err != nil {
		return err
	}
	var human bool
	var last, resumed, initVersion int64
	var selection string
	if err = tx.QueryRowContext(ctx, "SELECT human,last_message,resumed_at,selection,state_version FROM whatsapp_chats WHERE chat_key=$1 FOR UPDATE", chat).
		Scan(&human, &last, &resumed, &selection, &initVersion); err != nil {
		return err
	}
	markCompletedInTx := func() error {
		_, err := tx.ExecContext(ctx, "UPDATE whatsapp_events SET state='completed', claim_token='', lease_until=0 WHERE event_key=$1 AND claim_token=$2", event, claimToken)
		return err
	}

	var reply string
	switch {
	case sent < resumed || (sent < last && !m.Staff && !handoff):
		if err = markCompletedInTx(); err != nil {
			return err
		}
		return tx.Commit()
	case m.Staff:
		if _, err = tx.ExecContext(ctx, `UPDATE whatsapp_handoffs SET answered=$2,revision=revision+1 WHERE chat_key=$1 AND closed IS NULL AND answered IS NULL AND requested<=$2`, chat, sent); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE whatsapp_chats SET human=true,last_message=$2,selection='',resumed_at=$3,state_version=state_version+1 WHERE chat_key=$1", chat, max(last, sent), resumed); err != nil {
			return err
		}
		if err = markCompletedInTx(); err != nil {
			return err
		}
		return tx.Commit()
	case human && !isResume:
		if handoff && sent >= last {
			if err = b.requestStaff(ctx, tx, chat, m.Guest, sent); err != nil {
				return err
			}
		}
		// Staff already receive this thread. Never parse a booking in human mode.
		if _, err = tx.ExecContext(ctx, "UPDATE whatsapp_chats SET last_message=$2,state_version=state_version+1 WHERE chat_key=$1", chat, max(last, sent)); err != nil {
			return err
		}
		if err = markCompletedInTx(); err != nil {
			return err
		}
		return tx.Commit()
	case handoff:
		if err = b.requestStaff(ctx, tx, chat, m.Guest, sent); err != nil {
			return err
		}
		// Persist the pause even if Meta times out receiving the acknowledgement.
		if _, err = tx.ExecContext(ctx, "UPDATE whatsapp_chats SET human=true,last_message=$2,selection='',resumed_at=$3,state_version=state_version+1 WHERE chat_key=$1", chat, max(last, sent), resumed); err != nil {
			return err
		}
		if err = markCompletedInTx(); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return b.sendReply(ctx, event, m.Guest, "Dejo la conversación en manos del equipo. Escribí tu consulta acá mismo. Para volver al asistente, escribí bot.")
	}
	// Automated flow: commit the recoverable 'processing' event lease and release the DB connection
	// before running OpenAI/Ziggy/reservation lookups and Meta delivery.
	// Lock waits can outlast the provisional deadline. Start the full lease
	// while we own the row, just before making the claim visible.
	var leaseUntil int64
	renew := func(tx *sql.Tx) error {
		leaseUntil = b.now().Add(b.eventLeaseTTL()).Unix()
		_, err := tx.ExecContext(ctx, "UPDATE whatsapp_events SET lease_until=$2 WHERE event_key=$1",
			event, leaseUntil)
		return err
	}
	if err = renew(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}

	// Phase 2: Lock-free automated reply generation (OpenAI/Ziggy HTTP + standalone DB queries).
	if isResume {
		resumed = sent
	}
	human = false
	if last == 0 || sent-last > 1800 {
		selection = ""
		if b.ziggy != nil {
			text = "menú"
		}
	}
	reply, selection, err = b.reservationReply(ctx, text, selection, hex.EncodeToString(event), chat, now, bookingThread{b, m.Guest, m.Sent})
	if err != nil {
		b.releaseEventClaim(event, claimToken)
		return err
	}
	requestedMenu := selection == "menu"
	if requestedMenu {
		selection = ""
		reply = "La carta no está disponible por acá. Podés pedírsela al equipo."
	}
	if selection == "human" {
		human = true
		selection = ""
	} else if !strings.Contains(reply, welcome) {
		reply += "\nMenú · Volver al inicio"
	}
	if !human {
		reply += staffHint
	}
	if b.menuURL != "" && (requestedMenu || strings.Contains(reply, welcome)) {
		c := b.cfg
		var link string
		err = b.db.QueryRowContext(ctx, `SELECT coalesce(nullif(w.menu_url,''),CASE WHEN length(m.body) BETWEEN 16 AND 4194304 THEN $5::text ELSE '' END)`+whatsappMenuFrom, c.Business, c.Branch, c.Venue, c.ShareMenuPDF, b.menuURL).Scan(&link)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			b.releaseEventClaim(event, claimToken)
			return err
		}
		if link != "" && requestedMenu {
			reply = "Ver la carta (PDF): " + link + "\nMenú · Volver al inicio" + staffHint
		} else if link != "" {
			reply += "\n\nVer la carta (PDF): " + link
		}
	}

	// Reply generation may outlive the lease. Lock the event before checking
	// the clock so a stalled worker cannot deliver after another worker takes over.
	checkOwner := func(tx *sql.Tx, requireActive bool) error {
		var until int64
		err := tx.QueryRowContext(ctx, `SELECT lease_until FROM whatsapp_events
			WHERE event_key=$1 AND state='processing' AND claim_token=$2 FOR UPDATE`, event, claimToken).Scan(&until)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && requireActive && until <= b.now().Unix()) {
			return errWhatsAppEventInProgress
		}
		return err
	}

	commitChatState := func() error {
		wtx, err := b.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer wtx.Rollback()
		// After a successful send, finish even if time elapsed, provided nobody reclaimed the event.
		if err := checkOwner(wtx, human); err != nil {
			return err
		}
		var curHuman bool
		var curLast, curResumed, curVersion int64
		var curSelection string
		err = wtx.QueryRowContext(ctx, "SELECT human,last_message,resumed_at,selection,state_version FROM whatsapp_chats WHERE chat_key=$1 FOR UPDATE", chat).
			Scan(&curHuman, &curLast, &curResumed, &curSelection, &curVersion)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err = wtx.ExecContext(ctx, `INSERT INTO whatsapp_chats(chat_key,human,last_message,selection,resumed_at,state_version) VALUES($1,$2,$3,$4,$5,1)`,
				chat, human, max(last, sent), selection, resumed); err != nil {
				return err
			}
			if _, err = wtx.ExecContext(ctx, "UPDATE whatsapp_events SET state='completed', claim_token='', lease_until=0 WHERE event_key=$1 AND claim_token=$2", event, claimToken); err != nil {
				return err
			}
			return wtx.Commit()
		}
		if err != nil {
			return err
		}
		// Never let a stale automated reply or resume overwrite any concurrent chat transition
		// (including same-second staff handoffs).
		if curVersion != initVersion || (!human && ((curHuman && !isResume) || sent < curResumed || sent < curLast)) {
			if _, err = wtx.ExecContext(ctx, "UPDATE whatsapp_events SET state='completed', claim_token='', lease_until=0 WHERE event_key=$1 AND claim_token=$2", event, claimToken); err != nil {
				return err
			}
			return wtx.Commit()
		}
		if human {
			if err = b.requestStaff(ctx, wtx, chat, m.Guest, sent); err != nil {
				return err
			}
		} else if isResume {
			if _, err = wtx.ExecContext(ctx, "UPDATE whatsapp_handoffs SET closed=$2,revision=revision+1 WHERE chat_key=$1 AND closed IS NULL AND requested<=$2", chat, sent); err != nil {
				return err
			}
		}
		nextResumed := max(curResumed, resumed)
		if _, err = wtx.ExecContext(ctx, "UPDATE whatsapp_chats SET human=$2,last_message=$3,selection=$4,resumed_at=$5,state_version=state_version+1 WHERE chat_key=$1",
			chat, human, max(curLast, sent), selection, nextResumed); err != nil {
			return err
		}
		if _, err = wtx.ExecContext(ctx, "UPDATE whatsapp_events SET state='completed', claim_token='', lease_until=0 WHERE event_key=$1 AND claim_token=$2", event, claimToken); err != nil {
			return err
		}
		return wtx.Commit()
	}

	// Phase 3: Persist chat state and deliver Meta reply without holding DB locks during HTTP.
	if human {
		// Ziggy/model escalated to human: persist pause before calling Meta.
		if err := commitChatState(); err != nil {
			b.releaseEventClaim(event, claimToken)
			return err
		}
		if reply != "" {
			return b.sendReply(ctx, event, m.Guest, reply)
		}
		return nil
	}
	// Pre-send cross-instance guard: skip sending if another instance already transitioned this chat.
	var curHuman bool
	var curLast, curResumed, curVersion int64
	if err := b.db.QueryRowContext(ctx, "SELECT human,last_message,resumed_at,state_version FROM whatsapp_chats WHERE chat_key=$1", chat).
		Scan(&curHuman, &curLast, &curResumed, &curVersion); err == nil {
		if curVersion != initVersion || (curHuman && !isResume) || sent < curResumed || sent < curLast {
			return b.completeEventClaim(ctx, event, claimToken)
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		b.releaseEventClaim(event, claimToken)
		return err
	}
	if reply != "" {
		delivery, err := b.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer delivery.Rollback()
		if err := checkOwner(delivery, true); err != nil {
			return err
		}
		if err := renew(delivery); err != nil {
			return err
		}
		if err := delivery.Commit(); err != nil {
			return err
		}
		if b.now().Add(b.client.Timeout).Unix() > leaseUntil {
			b.releaseEventClaim(event, claimToken)
			return errWhatsAppEventInProgress
		}
		if err = b.sendReply(ctx, event, m.Guest, reply); err != nil {
			b.releaseEventClaim(event, claimToken)
			return err
		}
	}
	return commitChatState()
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

func (b *whatsappBot) reservationReply(ctx context.Context, text, selection, event string, chat []byte, now time.Time, thread bookingThread) (string, string, error) {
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
		catalog := reservationConciergeCatalog{svc, b.key, func() time.Time { return now }, true, &thread}
		opts, err := loadWhatsAppOptions(ctx, b.db, branch.scope.outlet, whatsappOptions{Contacts: c.Contacts})
		if err != nil {
			return "", "", err
		}
		return b.chatStep(ctx, catalog, c.Venue, branch, text, selection, aiTurn{branch.scope.outlet, event, chat, now}, opts.Contacts)
	}
	return unavailable, "", nil
}

// The editor and guest chat must agree about the first extra option.
func whatsappGreeting(ai, ziggy bool) (string, int) {
	if ziggy {
		return welcome + "\n3 · Hablar con Ziggy (IA de OpenAI)", 4
	}
	if ai {
		return welcome + "\n3 · Consultar disponibilidad con IA (opcional)", 4
	}
	return welcome, 3
}

// Keep the offered times so a number never changes meaning if a slot fills.
func (b *whatsappBot) chatStep(ctx context.Context, catalog reservationConciergeCatalog, venue string, branch publishedReservationBranch, text, selection string, ai aiTurn, contacts []whatsappContact) (string, string, error) {
	event, now := ai.event, ai.now
	menu, firstContact := whatsappGreeting(b.openAIKey != "", b.ziggy != nil)
	for i, contact := range contacts {
		menu += fmt.Sprintf("\n%d · %s", firstContact+i, contact.Label)
	}
	prev := strings.Fields(selection)
	rev := branch.Revision
	switch strings.ToLower(text) {
	case "bot", "menú", "menu", "inicio":
		return menu, "", nil
	}
	if len(prev) > 0 && prev[0] != rev {
		return "Cambió la disponibilidad del local. " + menu, "", nil
	}
	f := strings.Fields(text)
	if len(prev) == 0 {
		for i, contact := range contacts {
			if text == strconv.Itoa(firstContact+i) || strings.EqualFold(text, contact.Label) {
				return "Para hablar con " + contact.Label + ", abrí este chat de WhatsApp:\nhttps://wa.me/" + strings.TrimPrefix(contact.Phone, "+"), "", nil
			}
		}
		switch text {
		case "1":
			return dayPrompt, rev + " day", nil
		case "2":
			policy := branch.Policy
			if policy == "" {
				policy = "Consultá al equipo por la política de cancelación."
			}
			return policy + "\n" + menu, "", nil
		case "3":
			if b.openAIKey != "" {
				summary, err := budgetSummary(ctx, b.db, ai.outlet, b.pricing(), now)
				if err != nil || !summary.Priced || summary.Exhausted {
					return "La IA no está disponible. " + welcome, "", nil
				}
			}
			if b.ziggy != nil {
				return ziggyPrompt, rev + " ziggy", nil
			}
			if b.openAIKey != "" {
				return "Si querés usar IA, escribí IA y tu consulta de fecha y cantidad. Enviaremos ese texto a OpenAI. No incluyas datos personales. Ejemplo: IA mañana para cuatro.", rev + " ai", nil
			}
		}
	}
	if len(prev) == 2 {
		switch prev[1] {
		case "ziggy":
			if b.ziggy == nil || b.openAIKey == "" {
				return menu, "", nil
			}
			if len(f) > 1 && strings.EqualFold(f[0], "ia") {
				f = f[1:]
			}
			agent := *b.ziggy
			if b.db != nil {
				review, err := readZiggyReview(ctx, b.db, branch.scope.outlet, agent.facts)
				if err != nil {
					return "", "", err
				}
				agent.facts = review.guestFacts()
			}
			result := b.ziggyReplyUsing(ctx, &agent, strings.Join(f, " "), now, func(prompt, query string, result any) bool { return b.classify(ctx, ai, prompt, query, result) })
			switch result.Action {
			case "human":
				return ziggyHandoff, "human", nil
			case "answer":
				return result.Text, rev + " ziggy", nil
			case "menu":
				return "", "menu", nil
			case "policy":
				if branch.Policy == "" {
					return ziggyHandoff, "human", nil
				}
				return branch.Policy, rev + " ziggy", nil
			case "availability":
				day, err := reservationDay(result.Text)
				if err == nil && reservationBookableDay(day, now) && result.People >= 1 && result.People <= 12 {
					f = []string{result.Text, strconv.Itoa(result.People)}
					break
				}
				return dayPrompt, rev + " day", nil
			case "refuse":
				return "Solo puedo ayudarte con el local y las reservas.", rev + " ziggy", nil
			default:
				return ziggyUnavailable + "\n" + welcome, "", nil
			}
		case "ai":
			if b.openAIKey != "" && len(f) > 1 && strings.EqualFold(f[0], "ia") {
				day, n, ok := b.parseAvailability(ctx, strings.Join(f[1:], " "), ai)
				if ok {
					f = []string{day, strconv.Itoa(n)}
					break
				}
			}
			return dayPrompt, rev + " day", nil
		case "day", "date":
			switch text {
			case "1":
				text = "hoy"
			case "2":
				text = "mañana"
			case "3":
				return "Escribí el día y el mes, por ejemplo 25/12.", rev + " date", nil
			}
			day := bookingDate(text, now)
			date, err := reservationDay(day)
			if err != nil || !reservationBookableDay(date, now) {
				return "Revisá la fecha. " + dayPrompt, rev + " day", nil
			}
			return sizePrompt, rev + " " + day, nil
		default:
			n, err := strconv.Atoi(text)
			if err != nil || n < 1 || n > 12 {
				return sizePrompt, selection, nil
			}
			f = []string{prev[1], text}
		}
	}
	if len(prev) >= 5 && prev[3] == "slots" {
		if n, e := strconv.Atoi(text); e == nil && n >= 1 && n <= len(prev)-4 {
			text = prev[3+n]
		}
		if !strings.Contains(text, ":") {
			return "Elegí el número de un horario de la lista.", selection, nil
		}
		f = []string{text}
	}
	if len(prev) == 5 && prev[3] != "slots" && len(f) >= 2 && strings.EqualFold(f[0], "confirmo") {
		in := publicwhatsapp.Intent("confirmo reserva " + prev[1] + " " + prev[3] + " " + prev[2] + " | " + strings.Join(f[1:], " "))
		if in.Kind != publicconcierge.BookingRequest {
			return "Revisá el nombre y volvé a confirmar.", selection, nil
		}
		// Reuse the slot choice if sending the receipt failed and the guest confirms again.
		in.EventID = prev[4]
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
			return "Ese horario no está disponible. Elegí otro o volvé al menú.", selection, nil
		}
		return fmt.Sprintf("%s · %s a las %s · %s personas. %s\n%s\nPara pedir la mesa, escribí confirmo y tu nombre, por ejemplo: confirmo Ana Pérez.", branch.DisplayName, prev[1], when, prev[2], branch.Policy, strings.ReplaceAll(bookingConsent, "{restaurante}", branch.DisplayName)), strings.Join(prev[:3], " ") + " " + when + " wa-" + event, nil
	}
	if len(f) == 3 && (strings.EqualFold(f[2], "personas") || strings.EqualFold(f[2], "persona")) {
		f = f[:2]
	}
	if len(f) != 2 {
		return menu, "", nil
	}
	day := bookingDate(f[0], now)
	n, err := strconv.Atoi(f[1])
	if err != nil || n < 1 || n > 12 {
		return menu, "", nil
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
	options := fmt.Sprintf("Horarios para el %s · %d personas. Elegí un número.", day, n)
	for i, clock := range clocks {
		options += fmt.Sprintf("\n%d · %s", i+1, clock)
	}
	return options, fmt.Sprintf("%s %s %d slots %s", rev, day, n, strings.Join(clocks, " ")), nil
}

type whatsappReply string

func (w *whatsappReply) Publish(_ context.Context, r publicconcierge.Reply) error {
	*w = whatsappReply(r.Text)
	return nil
}
