package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
)

type whatsappOptions struct {
	bot       *whatsappBot
	number    connectionNumber
	pricing   aiPrices
	facts     ziggyFacts
	ai, ziggy bool
	Revision  int64             `json:"revision"`
	MenuURL   string            `json:"menu_url"`
	SharePDF  bool              `json:"share_pdf"`
	Contacts  []whatsappContact `json:"contacts"`
}

var menuDomain = regexp.MustCompile(`(?i)^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// Share a public link verbatim. Never fetch an operator-supplied URL on the server.
func validMenuURL(raw string) bool {
	if len(raw) > 1024 || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, " \\<>\"") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || !menuDomain.MatchString(u.Host) || len(u.Host) > 253 {
		return false
	}
	host := strings.ToLower(u.Host)
	return !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost")
}

func validWhatsAppContacts(contacts []whatsappContact) bool {
	if len(contacts) > 8 {
		return false
	}
	seen := map[string]bool{"bot": true, "menu": true, "menú": true, "inicio": true, "persona": true}
	for i, c := range contacts {
		label := strings.ToLower(c.Label)
		phone, ok := normalizeReservationPhone(c.Phone)
		if !ok || seen[label] || !whatsappContactLabel.MatchString(c.Label) || askStaff.MatchString(c.Label) {
			return false
		}
		seen[label] = true
		contacts[i].Phone = phone
	}
	return true
}

func loadWhatsAppOptions(ctx context.Context, q sqlQueryRower, outlet int64, defaults whatsappOptions) (whatsappOptions, error) {
	var raw []byte
	var o whatsappOptions
	err := q.QueryRowContext(ctx, `SELECT w.revision,w.share_pdf,w.menu_url,w.contacts FROM whatsapp_options w
 JOIN outlets o ON o.record_id=w.outlet_record_id WHERE o.id=$1`, outlet).Scan(&o.Revision, &o.SharePDF, &o.MenuURL, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		if defaults.Contacts == nil {
			defaults.Contacts = []whatsappContact{}
		}
		return defaults, nil
	}
	if err != nil {
		return o, err
	}
	err = json.Unmarshal(raw, &o.Contacts)
	return o, err
}

func (a *app) whatsappOptionsFor(r *http.Request, tx *sql.Tx, outlet int64) (whatsappOptions, bool, error) {
	var defaults whatsappOptions
	var scope whatsappMenu
	err := tx.QueryRowContext(r.Context(), `SELECT business_slug,slug,venue FROM reservation_public_branches WHERE outlet_id=$1`, outlet).Scan(&scope.business, &scope.branch, &scope.venue)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return defaults, false, err
	}
	defaults, configured := a.whatsappDefaults[scope]
	o, err := loadWhatsAppOptions(r.Context(), tx, outlet, defaults)
	o.pricing = defaults.pricing
	o.number = defaults.number
	o.bot = defaults.bot
	o.facts = defaults.facts
	o.ai, o.ziggy = defaults.ai, defaults.ziggy
	return o, configured, err
}

func (a *app) whatsappSettings(r *http.Request, tx *sql.Tx, outlet int64, body []byte) (int, any, error) {
	o, configured, err := a.whatsappOptionsFor(r, tx, outlet)
	if err != nil {
		return 0, nil, err
	}
	if r.Method == "PUT" {
		var in struct {
			Revision *int64            `json:"revision"`
			MenuURL  *string           `json:"menu_url"`
			SharePDF *bool             `json:"share_pdf"`
			Contacts []whatsappContact `json:"contacts"`
		}
		if err := decodeJSON(body, &in); err != nil {
			return 0, nil, err
		}
		if in.Revision == nil || in.SharePDF == nil || in.Contacts == nil || !validWhatsAppContacts(in.Contacts) {
			return 0, nil, problem{422, "Revisá las opciones y los teléfonos con código de país."}
		}
		if *in.Revision != o.Revision {
			return 0, nil, problem{409, "Otra persona cambió la configuración. Volvé a abrir WhatsApp."}
		}
		if in.MenuURL != nil {
			if *in.MenuURL != "" && !validMenuURL(*in.MenuURL) {
				return 0, nil, problem{422, "Ingresá un enlace público que empiece con https://."}
			}
			o.MenuURL = *in.MenuURL
		}
		o.Revision++
		o.SharePDF, o.Contacts = *in.SharePDF, in.Contacts
		raw, err := json.Marshal(o.Contacts)
		if err != nil {
			return 0, nil, err
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO whatsapp_options(outlet_record_id,revision,share_pdf,contacts,menu_url)
 SELECT record_id,$2,$3,$4,$5 FROM outlets WHERE id=$1
 ON CONFLICT(outlet_record_id) DO UPDATE SET revision=excluded.revision,share_pdf=excluded.share_pdf,contacts=excluded.contacts,menu_url=excluded.menu_url`, outlet, o.Revision, o.SharePDF, string(raw), o.MenuURL)
		if err != nil {
			return 0, nil, err
		}
	}
	delivery, err := deliverySummary(r.Context(), tx, outlet)
	if err != nil {
		return 0, nil, err
	}
	greeting, first := whatsappGreeting(o.ai, o.ziggy)
	return 200, map[string]any{
		"delivery": delivery, "options": o, "configured": configured, "ziggy": o.ziggy,
		"greeting": greeting, "first_contact": first, "staff_hint": staffHint,
	}, nil
}

func (a *app) mcpWhatsAppSettings(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	outlet, err := mcpReservationQueueScope(r, tx, s)
	if err != nil {
		return nil, err
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		return nil, badInput
	}
	o, configured, err := a.whatsappOptionsFor(r, tx, outlet)
	if err != nil {
		return nil, err
	}
	delivery, err := deliverySummary(r.Context(), tx, outlet)
	if err != nil {
		return nil, err
	}
	_, first := whatsappGreeting(o.ai, o.ziggy)
	var waiting int
	if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM whatsapp_handoffs h JOIN outlets o ON o.record_id=h.outlet WHERE o.id=$1 AND h.closed IS NULL AND h.answered IS NULL AND requested>$2`, outlet, time.Now().Add(-24*time.Hour).Unix()).Scan(&waiting); err != nil {
		return nil, err
	}
	review, err := readZiggyReview(r.Context(), tx, outlet, o.facts)
	if err != nil {
		return nil, err
	}
	budget, err := budgetSummary(r.Context(), tx, outlet, o.pricing, time.Now())
	if err != nil {
		return nil, err
	}
	conn, err := readConnection(r.Context(), tx, outlet, o.number, time.Now())
	if err != nil {
		return nil, err
	}
	return mcpclient.WhatsAppSettings{FirstContact: first, Connection: conn.Connection, Budget: budget, AnswersRevision: review.Revision, DietaryReview: review.Changed, Waiting: waiting, Delivery: delivery, Ziggy: o.ziggy, Configured: configured, SharePDF: o.SharePDF, ExternalMenu: o.MenuURL != "", ContactCount: len(o.Contacts), HandoffURL: mcpclient.WhatsAppURL(s.ID, outlet)}, nil
}
