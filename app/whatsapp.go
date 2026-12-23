package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

var whatsappContactLabel = regexp.MustCompile(`^[\p{L}][\p{L}0-9_-]{0,31}$`)

type whatsappContact struct {
	Label string
	Phone string
}

type whatsappConfig struct {
	Contacts                                            []whatsappContact
	BusinessID, PhoneNumberID, Business, Branch, Venue  string
	AppSecret, VerifyToken, AccessToken, ChatKey        string
	ShareMenuPDF                                        bool
	SharedInboxVerified                                 bool
	TestNumber, ConnectionOffline, PrivacyNoticeChecked bool
	OpenAIKeyFile, ZiggyFile                            string
	AIInputNanos, AIOutputNanos                         int64
	AIRatesUntil                                        string
	StaffOutletUUID                                     string
}

type chatLockEntry struct {
	mu   sync.Mutex
	refs int
}

type whatsappBot struct {
	menuURL     string
	openAIKey   string
	ziggy       *ziggyAgent
	cfg         whatsappConfig
	db          *sql.DB
	key         [32]byte
	now         func() time.Time
	eventLease  time.Duration
	client      *http.Client
	chatLocksMu sync.Mutex
	chatLocks   map[string]*chatLockEntry
}

func (b *whatsappBot) lockChat(chatKey string) func() {
	b.chatLocksMu.Lock()
	if b.chatLocks == nil {
		b.chatLocks = make(map[string]*chatLockEntry)
	}
	entry := b.chatLocks[chatKey]
	if entry == nil {
		entry = &chatLockEntry{}
		b.chatLocks[chatKey] = entry
	}
	entry.refs++
	b.chatLocksMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		b.chatLocksMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(b.chatLocks, chatKey)
		}
		b.chatLocksMu.Unlock()
	}
}

type whatsappWebhook struct {
	appSecret, verifyToken string
	numbers                map[string]*whatsappBot
	workers, staffWorkers  chan struct{}
}

func newWhatsApp(db *sql.DB, paths ...string) (*whatsappWebhook, error) {
	h := &whatsappWebhook{numbers: map[string]*whatsappBot{}, workers: make(chan struct{}, 8), staffWorkers: make(chan struct{}, 2)}
	scopes := make(map[whatsappMenu]bool)
	for _, path := range paths {
		b, err := loadWhatsAppNumber(db, path)
		if err != nil {
			return nil, err
		}
		c := b.cfg
		if len(h.numbers) == 0 {
			h.appSecret = c.AppSecret
			h.verifyToken = c.VerifyToken
		}
		if h.numbers[c.PhoneNumberID] != nil || c.AppSecret != h.appSecret || c.VerifyToken != h.verifyToken {
			return nil, errors.New("duplicate WhatsApp number or inconsistent app")
		}
		scope := whatsappMenu{c.Business, c.Branch, c.Venue}
		if c.StaffOutletUUID != "" {
			scope = whatsappMenu{branch: c.StaffOutletUUID}
		}
		if scopes[scope] {
			return nil, errors.New("duplicate WhatsApp branch mapping")
		}
		scopes[scope] = true
		h.numbers[c.PhoneNumberID] = b
	}
	if len(h.numbers) == 0 {
		return nil, errors.New("no WhatsApp numbers")
	}
	return h, nil
}

func loadWhatsAppNumber(db *sql.DB, path string) (*whatsappBot, error) {
	raw, err := readProviderSecretFile(path)
	if err != nil {
		return nil, err
	}
	var c whatsappConfig
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	digits := regexp.MustCompile("^[0-9]{1,24}$")
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || !c.SharedInboxVerified ||
		!digits.MatchString(c.BusinessID) || !digits.MatchString(c.PhoneNumberID) ||
		(c.StaffOutletUUID == "" && (!reservationValidSlug(c.Venue) || !reservationValidSlug(c.Business) || !reservationValidSlug(c.Branch))) ||
		(c.StaffOutletUUID != "" && (canonicalRecordUUID(c.StaffOutletUUID) == "" || c.Venue != "" || c.Branch != "" || c.Business != "" || c.ShareMenuPDF || len(c.Contacts) > 0)) ||
		!validReservationPublicationSecret(c.ChatKey) || len(c.AppSecret) < 32 || len(c.VerifyToken) < 32 || len(c.AccessToken) < 32 ||
		c.AppSecret == c.VerifyToken || c.VerifyToken == c.AccessToken || c.VerifyToken == c.ChatKey {
		return nil, errors.New("invalid WhatsApp config")
	}
	c.StaffOutletUUID = canonicalRecordUUID(c.StaffOutletUUID)
	if !validWhatsAppContacts(c.Contacts) {
		return nil, errors.New("invalid WhatsApp contact")
	}
	key, _ := base64.RawURLEncoding.DecodeString(c.ChatKey)
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	bot := &whatsappBot{cfg: c, db: db, key: [32]byte(key), now: time.Now, client: client}
	if c.OpenAIKeyFile != "" {
		bot.openAIKey, err = readProviderSecretFile(c.OpenAIKeyFile)
		if err != nil || !strings.HasPrefix(bot.openAIKey, "sk-") {
			return nil, errors.New("invalid optional OpenAI key file")
		}
	}
	if c.ZiggyFile != "" {
		bot.ziggy, err = loadZiggy(c)
		if err != nil {
			return nil, err
		}
	}
	return bot, nil
}

func (h *whatsappWebhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.receive(w, r, (*whatsappBot).enqueue)
}

func (h *whatsappWebhook) receive(w http.ResponseWriter, r *http.Request, accept func(*whatsappBot, context.Context, publicwhatsapp.Message) error) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		if q.Get("hub.mode") != "subscribe" || !hmac.Equal([]byte(q.Get("hub.verify_token")), []byte(h.verifyToken)) || q.Get("hub.challenge") == "" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, q.Get("hub.challenge"))
		return
	case http.MethodPost:
	default:
		w.WriteHeader(405)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(400)
		return
	}
	mac := hmac.New(sha256.New, []byte(h.appSecret))
	mac.Write(raw)
	if !hmac.Equal([]byte(r.Header.Get("X-Hub-Signature-256")), []byte("sha256="+hex.EncodeToString(mac.Sum(nil)))) {
		w.WriteHeader(403)
		return
	}
	for _, s := range publicwhatsapp.Statuses(raw) {
		b := h.numbers[s.Phone]
		if b == nil || b.cfg.BusinessID != s.Business || s.Timestamp > b.now().Add(time.Minute).Unix() || s.Timestamp <= b.now().Add(-receiptLifetime).Unix() {
			continue
		}
		if err = b.receipt(r.Context(), s); err != nil {
			w.WriteHeader(503)
			return
		}
	}
	for _, m := range publicwhatsapp.Messages(raw) {
		b := h.numbers[m.PhoneNumberID]
		if b == nil || b.cfg.BusinessID != m.BusinessID {
			continue
		}
		age := b.now().Sub(m.Sent)
		if age < -time.Minute || (age >= 23*time.Hour && (b.cfg.StaffOutletUUID != "" || !isOptOut(m))) {
			continue
		}
		// Bound concurrent webhook handlers; DB work runs in short transactions outside HTTP calls.
		pool := h.workers
		if b.cfg.StaffOutletUUID != "" {
			pool = h.staffWorkers
		}
		select {
		case pool <- struct{}{}:
		default:
			w.WriteHeader(503)
			return
		}
		if b.cfg.StaffOutletUUID != "" {
			err = b.processStaff(r.Context(), m)
		} else if m.MediaID == "" {
			err = accept(b, r.Context(), m)
		}
		<-pool
		if err != nil {
			w.WriteHeader(503)
			return
		}
	}
	w.WriteHeader(200)
}

func (b *whatsappBot) digest(kind, id string) []byte {
	h := hmac.New(sha256.New, b.key[:])
	io.WriteString(h, strings.Join([]string{kind, b.cfg.BusinessID, b.cfg.PhoneNumberID, b.cfg.Business, b.cfg.Branch, id}, "\x00"))
	return h.Sum(nil)
}

var errWhatsAppSendUnknown = errors.New("WhatsApp reply outcome unknown")

func (b *whatsappBot) send(ctx context.Context, to, text string) error {
	_, err := b.sendMessage(ctx, to, text, "")
	return err
}

var errWhatsAppRejected = errors.New("WhatsApp rejected reply")

func (b *whatsappBot) sendMessage(ctx context.Context, to, text, callback string) (string, error) {
	draft := publicwhatsapp.Draft{Callback: callback, MessagingProduct: "whatsapp", To: to, Type: "text", Text: &publicwhatsapp.DraftText{Body: text}}
	if list := b.choiceList(callback, text); list != nil {
		draft.Type, draft.Text, draft.Interactive = "interactive", nil, list
	}
	payload, err := json.Marshal(draft)
	if err != nil {
		return "", err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", "https://graph.facebook.com/v27.0/"+b.cfg.PhoneNumberID+"/messages", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+b.cfg.AccessToken)
	resp, err := b.client.Do(r)
	if err != nil {
		return "", errors.Join(errWhatsAppSendUnknown, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout {
		return "", errWhatsAppRejected
	}
	var result struct{ Messages []struct{ ID string } }
	if resp.StatusCode != 200 {
		return "", errors.New("WhatsApp did not accept reply")
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&result) != nil || len(result.Messages) != 1 || result.Messages[0].ID == "" {
		return "", errWhatsAppSendUnknown
	}
	return result.Messages[0].ID, nil
}

// Use the configured HTTPS authority, never an incoming Host header.
// Bind old links to their original business and branch even if a venue is renamed.
func (h *whatsappWebhook) configureMenus(a *app) {
	a.staffNumbers = make(map[string]bool)
	a.whatsappMenus = make(map[string]whatsappMenu)
	a.whatsappDefaults = make(map[whatsappMenu]whatsappOptions)
	for _, bot := range h.numbers {
		c := bot.cfg
		if c.StaffOutletUUID != "" {
			a.staffNumbers[c.StaffOutletUUID] = true
			continue
		}
		scope := whatsappMenu{c.Business, c.Branch, c.Venue}
		a.whatsappDefaults[scope] = whatsappOptions{bot: bot, ai: bot.openAIKey != "", number: bot.number(), pricing: bot.pricing(), ziggy: bot.ziggy != nil, SharePDF: c.ShareMenuPDF, Contacts: c.Contacts}
		if bot.ziggy != nil {
			opts := a.whatsappDefaults[scope]
			opts.facts = bot.ziggy.facts
			a.whatsappDefaults[scope] = opts
		}
		query := "business=" + c.Business + "&branch=" + c.Branch
		path := reservationMenuPath(c.Venue) + "?" + query
		a.whatsappMenus[path] = whatsappMenu{c.Business, c.Branch, c.Venue}
		bot.menuURL = "https://" + a.host + path
	}
}
