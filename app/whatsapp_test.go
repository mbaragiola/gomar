package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

type whatsappTransport func(*http.Request) (*http.Response, error)

func (f whatsappTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func whatsappFixture(t *testing.T, verified bool) string {
	t.Helper()
	c := whatsappConfig{BusinessID: "101", PhoneNumberID: "202", Business: "fixture-bakery", Branch: "centro", Venue: "fiction-bakery-north", AppSecret: strings.Repeat("s", 32), VerifyToken: strings.Repeat("v", 32), AccessToken: strings.Repeat("x", 40), ChatKey: strings.Repeat("A", 42) + "E", PrivacyNoticeChecked: true, SharedInboxVerified: verified}
	raw, _ := json.Marshal(c)
	path := t.TempDir() + "/config"
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWhatsAppIngress(t *testing.T) {
	if _, err := newWhatsApp(nil, whatsappFixture(t, false)); err == nil {
		t.Fatal("no human inbox")
	}
	path := whatsappFixture(t, true)
	if _, err := newWhatsApp(nil, path, path); err == nil {
		t.Fatal("ambiguous number")
	}
	other := whatsappFixture(t, true)
	data, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte(strings.Replace(string(data), "202", "303", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := newWhatsApp(nil, path, other); err == nil {
		t.Fatal("ambiguous branch defaults")
	}
	b, err := newWhatsApp(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		code         int
	}{
		{"GET", "?hub.mode=subscribe&hub.challenge=123&hub.verify_token=" + url.QueryEscape(b.verifyToken), 200},
		{"GET", "?hub.mode=subscribe&hub.challenge=123&hub.verify_token=wrong", 403},
		{"POST", "", 403}, {"PUT", "", 405},
	} {
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest(tc.method, "/webhooks/whatsapp"+tc.path, nil))
		if w.Code != tc.code || tc.code == 200 && w.Body.String() != "123" {
			t.Fatal(w.Code)
		}
	}
}

func TestWhatsAppStaffCapacityDoesNotBlockGuests(t *testing.T) {
	h, err := newWhatsApp(nil, whatsappFixture(t, true))
	if err != nil {
		t.Fatal(err)
	}
	for len(h.staffWorkers) < cap(h.staffWorkers) {
		h.staffWorkers <- struct{}{}
	}
	raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"%s"},"messages":[{"from":"111222333","timestamp":"%d","id":"wamid.%s","type":"text","text":{"body":%q}}]}}]}]}`, "202", time.Now().Unix(), "guest", "reservar")
	mac := hmac.New(sha256.New, []byte(h.appSecret))
	mac.Write([]byte(raw))
	delivered := 0
	for _, staff := range []bool{true, false} {
		if staff {
			h.numbers["202"].cfg.StaffOutletUUID = "staff"
		} else {
			h.numbers["202"].cfg.StaffOutletUUID = ""
		}
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw))
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		h.receive(w, r, func(*whatsappBot, context.Context, publicwhatsapp.Message) error { delivered++; return nil })
		if (staff && w.Code != 503) || (!staff && (w.Code != 200 || delivered != 1)) {
			t.Fatalf("staff=%t status=%d delivered=%d", staff, w.Code, delivered)
		}
	}
}

func TestPostgresWhatsAppReservationAndHuman(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	_, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery'),('fixture-cafe',2,'Cafe');
 INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true),('fixture-cafe','centro',2,3,'fiction-cafe-east',1,true)`)
	if err != nil {
		t.Fatal(err)
	}
	path := whatsappFixture(t, true)
	other := whatsappFixture(t, true)
	data, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.NewReplacer("fixture-bakery", "fixture-cafe", "fiction-bakery-north", "fiction-cafe-east", "202", "404", "101", "505").Replace(string(data)))
	if err = os.WriteFile(other, data, 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 11, 19, 12, 0, 0, 0, time.UTC)
	var replies []string
	var lastList *publicwhatsapp.List
	fail := false
	start := func() *whatsappWebhook {
		b, err := newWhatsApp(db, path, other)
		if err != nil {
			t.Fatal(err)
		}
		for phone, bot := range b.numbers {
			bot.now = func() time.Time { return now }
			bot.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
				var d publicwhatsapp.Draft
				if r.Method != "POST" || r.URL.String() != "https://graph.facebook.com/v27.0/"+phone+"/messages" || r.Header.Get("Authorization") != "Bearer "+bot.cfg.AccessToken || json.NewDecoder(r.Body).Decode(&d) != nil || d.To != "111222333" || d.Text == nil && d.Interactive == nil {
					t.Fatal("wrong recipient or request")
				}
				lastList = d.Interactive
				if d.Interactive != nil {
					replies = append(replies, d.Interactive.Body.Text)
				} else {
					replies = append(replies, d.Text.Body)
				}
				status := 200
				if fail {
					status = 500
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.test"}]}`))}, nil
			})
		}
		return b
	}
	b := start()
	post := func(id, body, phone, want string) {
		t.Helper()
		old := len(replies)
		raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"%s"},"messages":[{"from":"111222333","timestamp":"%d","id":"wamid.%s","type":"text","text":{"body":%q}}]}}]}]}`, phone, now.Unix(), id, body)
		if strings.HasPrefix(body, "choice.") {
			raw = strings.Replace(raw, fmt.Sprintf(`"type":"text","text":{"body":%q}`, body), fmt.Sprintf(`"type":"interactive","interactive":{"type":"list_reply","list_reply":{"id":%q}}`, body), 1)
		}
		if body == "other business" {
			raw = strings.NewReplacer(`"id":"101"`, `"id":"505"`, body, "mañana 4").Replace(raw)
		}
		if body == "staff" {
			raw = strings.NewReplacer(`"field":"messages"`, `"field":"smb_message_echoes"`, `"messages":[`, `"message_echoes":[`, `"from":`, `"to":`).Replace(raw)
		}
		mac := hmac.New(sha256.New, []byte(b.appSecret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		b.receive(w, r, (*whatsappBot).process)
		if (!fail && w.Code != 200) || (fail && w.Code != 503) || want == "" && len(replies) != old || want != "" && (len(replies) != old+1 || !strings.Contains(replies[old], want)) {
			t.Fatalf("%s got %d %q", id, w.Code, replies[old:])
		}
	}
	post("0", "mañana 4", "303", "")
	post("1", "mañana 4", "202", "12:00")
	post("1b", "13:00", "202", "no está disponible")
	post("2", "12:00", "202", "confirmo")
	post("3", "quiero hablar con una persona", "202", "equipo")
	b = start()
	post("3", "quiero hablar con una persona", "202", "")
	post("3a", "mañana 4", "404", "")
	post("3b", "other business", "404", "15:00")
	post("4", "confirmo Ana Pérez", "202", "")
	post("5", "mañana 4", "202", "")
	post("6", "bot", "202", "asistente")
	post("7", "confirmo Ana Pérez", "202", "asistente")
	post("7a", "staff", "202", "")
	post("7b", "mañana 4", "202", "")
	post("7c", "bot", "202", "asistente")
	now = now.Add(5 * time.Second)
	post("recent", "hola", "202", "asistente")
	now = now.Add(-time.Second)
	post("late-staff", "staff", "202", "")
	post("stale-resume", "bot", "202", "")
	now = now.Add(2 * time.Second)
	post("paused", "hola", "202", "")
	post("resume", "bot", "202", "asistente")
	now = now.Add(-time.Second)
	post("obsolete", "staff", "202", "")
	now = now.Add(3 * time.Second)
	post("active", "hola", "202", "asistente")
	now = now.Add(-time.Second)
	post("late-human", "0", "202", "equipo")
	now = now.Add(2 * time.Second)
	post("paused-again", "hola", "202", "")
	post("resume-again", "bot", "202", "asistente")
	post("7d", "hola", "202", "1 · Reservar")
	if strings.Contains(replies[len(replies)-1], "con IA") {
		t.Fatal("AI offered without key")
	}
	a := &app{db: db, host: "example.com"}
	handler := a.routes()
	const link = "https://example.com/api/v1/public/reservas/fiction-bakery-north/menu.pdf?business=fixture-bakery&branch=centro"
	const pdf = "%PDF-1.6\n%%synthetic\n%%EOF"
	download := func(method, target string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, target, nil).WithContext(ctx))
		if w.Code != status || status == 200 && (w.Header().Get("Content-Type") != "application/pdf" || method == "GET" && w.Body.String() != pdf || method == "HEAD" && w.Body.Len() != 0) {
			t.Fatalf("menu %d %s", w.Code, w.Body)
		}
	}
	b.numbers["202"].cfg.ShareMenuPDF = true
	b.configureMenus(a)
	post("pdf-missing", "hola", "202", "asistente")
	if strings.Contains(replies[len(replies)-1], "https://") {
		t.Fatal("offered missing PDF")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id,username,password,active,staff,superuser) VALUES(1,'menu-fixture','unused',true,false,false)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_menus(outlet_id,body,updated_at,updated_by) VALUES(1,$1,$2,1),(3,$1,$2,1)`, []byte(pdf), now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	post("pdf-live", "hola", "202", "Ver la carta (PDF): "+link)
	download("GET", link, 200)
	download("HEAD", link, 200)
	download("GET", strings.Replace(link, "fixture-bakery", "fixture-cafe", 1), 404)
	download("GET", "https://example.com/api/v1/public/reservas/fiction-cafe-east/menu.pdf?business=fixture-cafe&branch=centro", 404)
	const otherMenu = "https://menu.example.org/carta.pdf?idioma=es"
	if _, err := db.ExecContext(ctx, `INSERT INTO whatsapp_options(outlet_record_id,revision,share_pdf,contacts,menu_url) SELECT record_id,1,true,'[]',$1 FROM outlets WHERE id=1`, otherMenu); err != nil {
		t.Fatal(err)
	}
	post("external", "hola", "202", otherMenu)
	download("GET", link, 404)
	if _, err := db.ExecContext(ctx, "DELETE FROM reservation_menus WHERE outlet_id=1"); err != nil {
		t.Fatal(err)
	}
	download("GET", link, 404)
	post("external-no-upload", "hola", "202", otherMenu)
	if _, err := db.ExecContext(ctx, `UPDATE whatsapp_options SET share_pdf=false`); err != nil {
		t.Fatal(err)
	}
	post("external-off", "hola", "202", "asistente")
	if strings.Contains(replies[len(replies)-1], otherMenu) {
		t.Fatal("offered disabled link")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM whatsapp_options`); err != nil {
		t.Fatal(err)
	}
	post("pdf-removed", "menú", "202", "asistente")
	if strings.Contains(replies[len(replies)-1], "https://") {
		t.Fatal("offered deleted or other tenant's PDF")
	}
	b.numbers["202"].cfg.Contacts = []whatsappContact{{"Eventos", "+12025550100"}}
	post("events-menu", "hola", "202", "3 · Eventos")
	tap := lastList.Action.Sections[0].Rows[2].ID
	b.numbers["202"].cfg.Contacts = []whatsappContact{{"Pedidos", "+12025550101"}, {"Eventos", "+12025550100"}}
	post("events-stale", "3", "202", "Elegí de nuevo")
	post("events-forwarded", tap, "202", "Elegí de nuevo")
	b.numbers["202"].cfg.Contacts = []whatsappContact{{"Eventos", "+12025550100"}}
	post("events-refresh", "menú", "202", "3 · Eventos")
	tap = lastList.Action.Sections[0].Rows[2].ID
	post("events-tap", tap, "202", "https://wa.me/12025550100")
	post("events-repeat", tap, "202", "Elegí de nuevo")
	post("events-number", "3", "202", "https://wa.me/12025550100")
	post("events-label", "eventos", "202", "https://wa.me/12025550100")
	if strings.Contains(replies[len(replies)-1], "?") {
		t.Fatal("unexpected forwarded text")
	}
	post("7e", "2", "202", "política")
	post("7f", "1", "202", "Mañana")
	post("7g", "3", "202", "día y el mes")
	post("7h", "20/11", "202", "Cuántas")
	post("7i", "0", "202", "equipo")
	post("7j", "1", "202", "")
	post("7k", "bot", "202", "asistente")
	post("7l", "1", "202", "Mañana")
	post("7m", "2", "202", "Cuántas")
	post("7n", "13", "202", "Cuántas")
	post("8", "4", "202", "1 · 12:00")
	post("8a", "2", "202", "lista")
	post("9", "1", "202", "confirmo")
	fail = true
	post("10", "confirmo Ana Pérez", "202", "todavía no está confirmada")
	fail = false
	post("10-retyped", "confirmo Ana Pérez", "202", "Ya recibimos")
	post("10", "confirmo Ana Pérez", "202", "")
	post("10", "confirmo Ana Pérez", "202", "")
	bot := b.numbers["202"]
	bot.openAIKey = "sk-fixture"
	seedAIBudget(t, bot)
	calls := 0
	meta := bot.client.Transport
	bot.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "graph.facebook.com" {
			return meta.RoundTrip(r)
		}
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.URL.String() != "https://api.openai.com/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-fixture" || strings.Contains(string(body), "111222333") || strings.Contains(string(body), "Ana Pérez") || !strings.Contains(string(body), "mañana para cuatro") {
			t.Fatal("unexpected model request")
		}
		status := 200
		if calls == 2 {
			status = 503
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"usage":{"prompt_tokens":100,"completion_tokens":25},"choices":[{"message":{"content":"{\"intent\":\"availability\",\"date\":\"2030-11-20\",\"people\":4}"}}]}`))}, nil
	})
	if _, err := db.Exec("UPDATE whatsapp_ai_budget SET cents=0"); err != nil {
		t.Fatal(err)
	}
	post("pre-ai-choice", "3", "202", "Cambió o venció la opción")
	post("no-budget", "3", "202", "La IA no está disponible")
	if !strings.Contains(replies[len(replies)-1], welcome) || !strings.Contains(replies[len(replies)-1], staffHint) || calls != 0 {
		t.Fatal("fixed menu missing")
	}
	if _, err := db.Exec("UPDATE whatsapp_ai_budget SET cents=100"); err != nil {
		t.Fatal(err)
	}
	post("ai0", "menú", "202", "con IA")
	post("events-ai", "4", "202", "https://wa.me/12025550100")
	post("ai1", "3", "202", "OpenAI")
	post("ai2", "mañana para cuatro", "202", "Mañana")
	post("ai3", "menú", "202", "asistente")
	post("ai4", "3", "202", "OpenAI")
	post("ai5", "IA mañana para cuatro", "202", "12:00")
	post("ai6", "menú", "202", "asistente")
	post("ai7", "3", "202", "OpenAI")
	post("ai8", "IA mañana para cuatro", "202", "Mañana")
	if calls != 2 {
		t.Fatal(calls)
	}
	bot.ziggy = &ziggyAgent{run: func(ctx context.Context, turn ziggyTurn) ziggyResult {
		switch turn.Query {
		case "carta":
			return ziggyResult{Action: "menu"}
		case "hay patio":
			return ziggyResult{Action: "answer", Text: "Patio disponible si no llueve."}
		case "alergia":
			return ziggyResult{Action: "human"}
		case "mañana para cuatro":
			return ziggyResult{Action: "availability", Text: "2030-11-20", People: 4}
		}
		return ziggyResult{}
	}}
	expectedCalls := 2
	if os.Getenv("GOMAR_ZIGGY_TEST") == "1" {
		expectedCalls++
		bot.cfg.ZiggyFile = t.TempDir() + "/profile"
		bot.cfg.OpenAIKeyFile = "test"
		if err := os.WriteFile(bot.cfg.ZiggyFile, []byte(`{"business":"fixture-bakery","branch":"centro","venue":"fiction-bakery-north","facts":{"seating":"Patio disponible si no llueve."}}`), 0600); err != nil {
			t.Fatal(err)
		}
		bot.ziggy, err = loadZiggy(bot.cfg)
		if err != nil {
			t.Fatal(err)
		}
	}
	b.configureMenus(a)
	if !a.whatsappDefaults[whatsappMenu{"fixture-bakery", "centro", "fiction-bakery-north"}].ziggy || a.whatsappDefaults[whatsappMenu{"fixture-cafe", "centro", "fiction-cafe-east"}].ziggy {
		t.Fatal("branch status")
	}
	now = now.Add(31 * time.Minute)
	post("ziggy1", "mañana 4", "202", "3 · Hablar con Ziggy")
	for _, option := range []string{welcome, "1 · Reservar", "2 · Ver", "4 · Eventos", staffHint} {
		if !strings.Contains(replies[len(replies)-1], option) {
			t.Fatal("missing menu option", option)
		}
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM whatsapp_chats WHERE chat_key=$1", bot.digest("chat", "111222333")); err != nil {
		t.Fatal(err)
	}
	post("ziggy-new", "3", "202", welcome)
	post("ziggy2", "3", "202", "OpenAI")
	post("ziggy3", "hay patio", "202", "Patio disponible")
	post("ziggy-person", "quiero que me atienda una persona real", "202", "equipo")
	post("ziggy-paused", "3", "202", "")
	post("ziggy-insist", "quiero un humano", "202", "")
	post("ziggy-resume", "bot", "202", "3 · Hablar con Ziggy")
	post("ziggy-rejoin", "3", "202", "OpenAI")
	post("ziggy4", "IA alergia", "202", "equipo")
	post("ziggy5", "mañana 4", "202", "")
	post("ziggy6", "bot", "202", "Ziggy")
	post("ziggy-menu1", "3", "202", "OpenAI")
	post("ziggy-menu2", "IA carta", "202", "La carta no está disponible")
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_menus(outlet_id,body,updated_at,updated_by) VALUES(1,$1,$2,1)`, []byte(pdf), now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	post("ziggy-menu3", "3", "202", "OpenAI")
	post("ziggy-menu4", "IA carta", "202", link)
	post("ziggy7", "3", "202", "OpenAI")
	post("ziggy8", "mañana para cuatro", "202", "12:00")
	post("ziggy9", "menú", "202", "Ziggy")
	if calls != expectedCalls {
		t.Fatal("unexpected extra model call")
	}
	if _, err := db.ExecContext(ctx, "UPDATE reservation_public_branches SET enabled=false,revision=2"); err != nil {
		t.Fatal(err)
	}
	post("11", "mañana 4", "202", "")
	post("12", "humano", "202", "")
	post("13", "mañana 4", "202", "")
	var total, correct int
	if err := db.QueryRowContext(ctx, "SELECT count(*),count(*) FILTER (WHERE outlet_id=1 AND status='pending' AND guest_name='Ana Pérez') FROM reservation_requests").Scan(&total, &correct); err != nil || total != 1 || correct != 1 {
		t.Fatal(total, correct, err)
	}
}

func TestWhatsAppOptionalKeyPerNumber(t *testing.T) {
	path := whatsappFixture(t, true)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg whatsappConfig
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.OpenAIKeyFile = t.TempDir() + "/key"
	if err = os.WriteFile(cfg.OpenAIKeyFile, []byte("sk-fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	b, err := loadWhatsAppNumber(nil, path)
	if err != nil || b.openAIKey != "sk-fixture" {
		t.Fatal("failed to load local key")
	}
	if err = os.Chmod(cfg.OpenAIKeyFile, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = loadWhatsAppNumber(nil, path); err == nil {
		t.Fatal("accepted shared key file")
	}
}

func TestWhatsAppContactConfig(t *testing.T) {
	path := whatsappFixture(t, true)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c whatsappConfig
	if err = json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label, phone string
		ok           bool
	}{
		{"Eventos", "+12025550100", true},
		{"Fiestas", "https://example.com", false},
		{"Eventos", "+12025550100?text=oops", false},
		{"Eventos\n0", "+12025550100", false},
	} {
		c.Contacts = []whatsappContact{{tc.label, tc.phone}}
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		_, err = loadWhatsAppNumber(nil, path)
		if (err == nil) != tc.ok {
			t.Fatal(tc.label, err)
		}
	}
}

func TestWhatsAppMenuURL(t *testing.T) {
	for _, raw := range []string{"https://menu.example.com/carta.pdf", "https://example.org/view?id=12&lang=es"} {
		if !validMenuURL(raw) {
			t.Errorf("rejected %q", raw)
		}
	}
	for _, raw := range []string{"http://example.org/menu.pdf", "https://example.org/a b", "https://localhost", "https://127.0.0.1/x", "https://user@example.org/menu", "https://foo.local/menu", "https://example.org/\nother", "https://example.org/" + strings.Repeat("x", 1024)} {
		if validMenuURL(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestWhatsAppGreetingPreview(t *testing.T) {
	for _, mode := range []struct {
		key    string
		ziggy  *ziggyAgent
		first  int
		option string
	}{
		{"", nil, 3, ""},
		{"test", nil, 4, "3 · Consultar disponibilidad con IA (opcional)"},
		{"test", &ziggyAgent{}, 4, "3 · Hablar con Ziggy (IA de OpenAI)"},
	} {
		bot := whatsappBot{openAIKey: mode.key, ziggy: mode.ziggy}
		greeting, first := whatsappGreeting(mode.key != "", mode.ziggy != nil)
		if first != mode.first || !strings.Contains(greeting, mode.option) {
			t.Fatalf("unexpected option %d in %q", first, greeting)
		}
		var contacts []whatsappContact
		for i := 0; i <= 8; i++ {
			got, _, err := bot.chatStep(t.Context(), reservationConciergeCatalog{}, "", publishedReservationBranch{}, "menú", "", aiTurn{now: time.Now()}, contacts)
			if err != nil || got != greeting {
				t.Fatalf("preview %q, chat %q, error %v", greeting, got, err)
			}
			label := fmt.Sprintf("Destino%d", i)
			contacts = append(contacts, whatsappContact{label, "+12025550100"})
			greeting += fmt.Sprintf("\n%d · %s", first+i, label)
		}
	}
}

func TestWhatsAppChatLockSerializesAndCleansUp(t *testing.T) {
	bot := &whatsappBot{}
	var active atomic.Int32
	var maxConcurrent atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := bot.lockChat("same-guest")
			defer unlock()
			cur := active.Add(1)
			for {
				prev := maxConcurrent.Load()
				if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			active.Add(-1)
		}()
	}
	wg.Wait()
	if maxConcurrent.Load() != 1 {
		t.Fatalf("same-chat requests overlapped: maxConcurrent=%d", maxConcurrent.Load())
	}
	bot.chatLocksMu.Lock()
	remaining := len(bot.chatLocks)
	bot.chatLocksMu.Unlock()
	if remaining != 0 {
		t.Fatalf("chat lock map leaked %d entries", remaining)
	}
}

func TestPostgresWhatsAppNoDBLockDuringExternalHTTP(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
		INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true)`); err != nil {
		t.Fatal(err)
	}
	path := whatsappFixture(t, true)
	b, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 11, 19, 12, 0, 0, 0, time.UTC)
	bot := b.numbers["202"]
	bot.now = func() time.Time { return now }
	bot.openAIKey = "sk-fixture"
	seedAIBudget(t, bot)

	signAndPost := func(guest, id, body string) int {
		raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":%q,"timestamp":"%d","id":"wamid.%s","type":"text","text":{"body":%q}}]}}]}]}`, guest, now.Unix(), id, body)
		mac := hmac.New(sha256.New, []byte(b.appSecret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		b.receive(w, r, (*whatsappBot).process)
		return w.Code
	}

	// Prime guest 111222331 into AI mode first using an immediate transport.
	bot.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})
	if code := signAndPost("111222331", "prime-1", "3"); code != 200 {
		t.Fatalf("prime AI mode: status=%d", code)
	}

	// Block OpenAI and Meta HTTP calls and verify DB pool InUse == 0 while blocked.
	openAIEntered := make(chan struct{}, 1)
	openAIRelease := make(chan struct{})
	const concurrentGuests = 6
	metaEntered := make(chan struct{}, concurrentGuests)
	metaRelease := make(chan struct{})

	bot.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.openai.com" {
			openAIEntered <- struct{}{}
			<-openAIRelease
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"usage":{"prompt_tokens":100,"completion_tokens":25},"choices":[{"message":{"content":"{\"intent\":\"availability\",\"date\":\"2030-11-20\",\"people\":4}"}}]}`))}, nil
		}
		metaEntered <- struct{}{}
		<-metaRelease
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})

	codes := make([]int, concurrentGuests)
	var wg sync.WaitGroup
	for i := range concurrentGuests {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			guest := fmt.Sprintf("11122233%d", idx+1)
			text := "mañana 4"
			if idx == 0 {
				text = "IA mañana para cuatro"
			}
			codes[idx] = signAndPost(guest, fmt.Sprintf("concurrent-%d", idx), text)
		}(i)
	}

	// Wait until guest-1 enters OpenAI HTTP and the other 5 guests enter Meta HTTP.
	<-openAIEntered
	for range concurrentGuests - 1 {
		<-metaEntered
	}
	if inUse := db.Stats().InUse; inUse != 0 {
		close(openAIRelease)
		close(metaRelease)
		wg.Wait()
		t.Fatalf("expected 0 DB connections in use during OpenAI/Meta HTTP waits, got %d", inUse)
	}
	close(openAIRelease)
	// Wait for guest-1 to reach Meta HTTP too and verify InUse == 0 again.
	<-metaEntered
	if inUse := db.Stats().InUse; inUse != 0 {
		close(metaRelease)
		wg.Wait()
		t.Fatalf("expected 0 DB connections in use while all 6 guests wait on Meta HTTP, got %d", inUse)
	}
	close(metaRelease)
	wg.Wait()

	for i, code := range codes {
		if code != 200 {
			t.Fatalf("guest-%d got HTTP %d, want 200", i+1, code)
		}
	}

	// Verify per-chat serialization: two simultaneous messages for the same guest never overlap.
	var metaActive atomic.Int32
	var metaMaxOverlap atomic.Int32
	bot.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		cur := metaActive.Add(1)
		for {
			prev := metaMaxOverlap.Load()
			if cur <= prev || metaMaxOverlap.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		metaActive.Add(-1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})
	var sameWG sync.WaitGroup
	sameCodes := make([]int, 2)
	for i := range 2 {
		sameWG.Add(1)
		go func(idx int) {
			defer sameWG.Done()
			sameCodes[idx] = signAndPost("111222999", fmt.Sprintf("serial-%d", idx), "hola")
		}(i)
	}
	sameWG.Wait()
	if metaMaxOverlap.Load() != 1 {
		t.Fatalf("expected same-guest messages to serialize, got max overlap %d", metaMaxOverlap.Load())
	}
	for i, code := range sameCodes {
		if code != 200 {
			t.Fatalf("serial-%d got HTTP %d, want 200", i, code)
		}
	}
	bot.chatLocksMu.Lock()
	leaked := len(bot.chatLocks)
	bot.chatLocksMu.Unlock()
	if leaked != 0 {
		t.Fatalf("expected 0 leaked chat locks, got %d", leaked)
	}
}

func TestPostgresWhatsAppTwoInstancesDeduplicateSameEvent(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
		INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true)`); err != nil {
		t.Fatal(err)
	}
	path := whatsappFixture(t, true)
	instA, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	instB, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 11, 19, 12, 0, 0, 0, time.UTC)

	var totalSends atomic.Int32
	metaEntered := make(chan struct{}, 2)
	metaRelease := make(chan struct{})
	var failMeta atomic.Bool

	for _, inst := range []*whatsappWebhook{instA, instB} {
		bot := inst.numbers["202"]
		bot.now = func() time.Time { return now }
		bot.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
			totalSends.Add(1)
			metaEntered <- struct{}{}
			<-metaRelease
			status := 200
			if failMeta.Load() {
				status = 500
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
		})
	}

	postTo := func(inst *whatsappWebhook, raw string) int {
		mac := hmac.New(sha256.New, []byte(inst.appSecret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		inst.receive(w, r, (*whatsappBot).process)
		return w.Code
	}

	dupRaw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222444","timestamp":"%d","id":"wamid.dup-cross-inst","type":"text","text":{"body":"mañana 4"}}]}}]}]}`, now.Unix())

	var wg sync.WaitGroup
	var codeA, codeB int
	start := make(chan struct{})
	wg.Add(2)
	go func() { defer wg.Done(); <-start; codeA = postTo(instA, dupRaw) }()
	go func() { defer wg.Done(); <-start; codeB = postTo(instB, dupRaw) }()
	close(start)

	// Exactly one instance claims the event and reaches Meta HTTP with zero DB connections held.
	<-metaEntered
	time.Sleep(40 * time.Millisecond)
	if inUse := db.Stats().InUse; inUse != 0 {
		close(metaRelease)
		wg.Wait()
		t.Fatalf("expected 0 DB connections in use during cross-instance Meta send, got %d", inUse)
	}
	close(metaRelease)
	wg.Wait()

	if !((codeA == 200 && codeB == 503) || (codeA == 503 && codeB == 200)) {
		t.Fatalf("expected one 200 owner and one 503 in-progress duplicate, got A=%d B=%d", codeA, codeB)
	}
	if sends := totalSends.Load(); sends != 1 {
		t.Fatalf("duplicate Meta sends across two instances: got %d, want 1", sends)
	}
	// Once completed, a retry of the same event acknowledges with 200 and does not re-send.
	if code := postTo(instB, dupRaw); code != 200 {
		t.Fatalf("expected 200 on post-completion retry, got %d", code)
	}
	if sends := totalSends.Load(); sends != 1 {
		t.Fatalf("post-completion duplicate re-sent Meta message: got %d, want 1", sends)
	}
	var storedEvents int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM whatsapp_events").Scan(&storedEvents); err != nil || storedEvents != 1 {
		t.Fatalf("stored events=%d err=%v, want 1", storedEvents, err)
	}

	// An ambiguous result must not cause a second dispatch on another instance.
	totalSends.Store(0)
	metaRelease = make(chan struct{})
	close(metaRelease)
	failMeta.Store(true)
	retryRaw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222444","timestamp":"%d","id":"wamid.retryable-1","type":"text","text":{"body":"hola"}}]}}]}]}`, now.Add(time.Second).Unix())
	if code := postTo(instA, retryRaw); code != 503 {
		t.Fatalf("expected 503 on failed Meta send, got %d", code)
	}
	failMeta.Store(false)
	if code := postTo(instB, retryRaw); code != 200 {
		t.Fatalf("expected 200 on duplicate callback, got %d", code)
	}
	if sends := totalSends.Load(); sends != 1 {
		t.Fatalf("expected one dispatch despite a retry, got %d", sends)
	}
	t.Logf("two-instance dedup: duplicate_sends=1 stored_events=%d in_use_during_http=0 retry_suppressed=true", storedEvents)

	// Queue A for longer than the lease, then retry on B during delivery.
	totalSends.Store(0)
	metaEntered = make(chan struct{}, 1)
	metaRelease = make(chan struct{})
	instB.numbers["202"].client.Transport = whatsappTransport(func(*http.Request) (*http.Response, error) {
		totalSends.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})
	bot := instA.numbers["202"]
	key := hex.EncodeToString(bot.digest("chat", "111222444"))
	unlock := bot.lockChat(key)
	queued := strings.Replace(retryRaw, "wamid.retryable-1", "wamid.queued", 1)
	done := make(chan int, 1)
	go func() { done <- postTo(instA, queued) }()
	for {
		bot.chatLocksMu.Lock()
		waiting := bot.chatLocks[key].refs == 2
		bot.chatLocksMu.Unlock()
		if waiting {
			break
		}
		if ctx.Err() != nil {
			unlock()
			close(metaRelease)
			t.Fatal("request never queued")
		}
		time.Sleep(time.Millisecond)
	}
	now = now.Add(31 * time.Second)
	unlock()
	select {
	case <-metaEntered:
	case code := <-done:
		t.Fatalf("queued request returned %d before delivery", code)
	}
	codeB = postTo(instB, queued)
	close(metaRelease)
	codeA = <-done
	t.Logf("queued 31s: owner=%d duplicate=%d sends=%d", codeA, codeB, totalSends.Load())
	if codeA != 200 || codeB != 503 || totalSends.Load() != 1 {
		t.Fatal("queued event must have exactly one active owner")
	}
}

func TestPostgresWhatsAppCrossInstanceStaffHandoffNotOverwritten(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
		INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true)`); err != nil {
		t.Fatal(err)
	}
	path := whatsappFixture(t, true)
	instA, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	instB, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 11, 19, 12, 0, 0, 0, time.UTC)

	metaEntered := make(chan struct{}, 1)
	metaRelease := make(chan struct{})
	instA.numbers["202"].now = func() time.Time { return now }
	instA.numbers["202"].client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		metaEntered <- struct{}{}
		<-metaRelease
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})
	instB.numbers["202"].now = func() time.Time { return now.Add(time.Second) }
	instB.numbers["202"].client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})

	postTo := func(inst *whatsappWebhook, raw string) int {
		mac := hmac.New(sha256.New, []byte(inst.appSecret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		inst.receive(w, r, (*whatsappBot).process)
		return w.Code
	}

	autoRaw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222555","timestamp":"%d","id":"wamid.auto-race","type":"text","text":{"body":"mañana 4"}}]}}]}]}`, now.Unix())
	staffRaw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"smb_message_echoes","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"message_echoes":[{"to":"111222555","timestamp":"%d","id":"wamid.staff-handoff","type":"text","text":{"body":"Te atiendo yo"}}]}}]}]}`, now.Add(time.Second).Unix())

	var codeA int
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); codeA = postTo(instA, autoRaw) }()

	// Wait until instA is in flight on Meta HTTP, then deliver a staff echo on instB.
	<-metaEntered
	if codeB := postTo(instB, staffRaw); codeB != 200 {
		close(metaRelease)
		wg.Wait()
		t.Fatalf("staff echo on instB failed: %d", codeB)
	}
	close(metaRelease)
	wg.Wait()
	if codeA != 200 {
		t.Fatalf("auto reply on instA failed: %d", codeA)
	}

	chatKey := instA.numbers["202"].digest("chat", "111222555")
	var human bool
	var selection string
	if err := db.QueryRowContext(ctx, "SELECT human, selection FROM whatsapp_chats WHERE chat_key=$1", chatKey).Scan(&human, &selection); err != nil {
		t.Fatal(err)
	}
	if !human || selection != "" {
		t.Fatalf("stale automated reply overwrote staff handoff: human=%t selection=%q", human, selection)
	}
}

func TestPostgresWhatsAppCrossInstanceSameSecondResumeDoesNotOverwriteStaffHandoff(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
		INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true)`); err != nil {
		t.Fatal(err)
	}
	path := whatsappFixture(t, true)
	instA, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	instB, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	sameSecond := time.Date(2030, 11, 19, 12, 0, 0, 0, time.UTC)

	metaEntered := make(chan struct{}, 1)
	metaRelease := make(chan struct{})
	instA.numbers["202"].now = func() time.Time { return sameSecond }
	instA.numbers["202"].client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		metaEntered <- struct{}{}
		<-metaRelease
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})
	instB.numbers["202"].now = func() time.Time { return sameSecond }
	instB.numbers["202"].client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.ok"}]}`))}, nil
	})

	postTo := func(inst *whatsappWebhook, raw string) int {
		mac := hmac.New(sha256.New, []byte(inst.appSecret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		inst.receive(w, r, (*whatsappBot).process)
		return w.Code
	}

	// Guest sends "bot" (resume) and staff echoes in the exact same Unix second.
	resumeRaw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222666","timestamp":"%d","id":"wamid.resume-same-sec","type":"text","text":{"body":"bot"}}]}}]}]}`, sameSecond.Unix())
	staffRaw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"smb_message_echoes","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"message_echoes":[{"to":"111222666","timestamp":"%d","id":"wamid.staff-same-sec","type":"text","text":{"body":"Te atiendo yo"}}]}}]}]}`, sameSecond.Unix())

	var codeA int
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); codeA = postTo(instA, resumeRaw) }()

	<-metaEntered
	if inUse := db.Stats().InUse; inUse != 0 {
		close(metaRelease)
		wg.Wait()
		t.Fatalf("expected 0 DB connections in use during Meta HTTP, got %d", inUse)
	}
	if codeB := postTo(instB, staffRaw); codeB != 200 {
		close(metaRelease)
		wg.Wait()
		t.Fatalf("same-second staff echo on instB failed: %d", codeB)
	}
	close(metaRelease)
	wg.Wait()
	if codeA != 200 {
		t.Fatalf("resume on instA failed: %d", codeA)
	}

	chatKey := instA.numbers["202"].digest("chat", "111222666")
	var human bool
	var selection string
	if err := db.QueryRowContext(ctx, "SELECT human, selection FROM whatsapp_chats WHERE chat_key=$1", chatKey).Scan(&human, &selection); err != nil {
		t.Fatal(err)
	}
	if !human || selection != "" {
		t.Fatalf("same-second resume overwrote concurrent staff handoff: human=%t selection=%q", human, selection)
	}
	t.Logf("same-second resume vs staff handoff: human=%t selection=%q", human, selection)
}

func TestPostgresWhatsAppCrashRecoveryReclaimsExpiredProcessingEvent(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
		INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true)`); err != nil {
		t.Fatal(err)
	}
	path := whatsappFixture(t, true)
	instA, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	instB, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}

	baseTime := time.Date(2030, 11, 19, 12, 0, 0, 0, time.UTC)
	var clockB atomic.Int64
	clockB.Store(baseTime.Unix())

	var sendsB atomic.Int32
	instA.numbers["202"].now = func() time.Time { return baseTime }
	instA.numbers["202"].eventLease = 5 * time.Second
	instA.numbers["202"].client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		if inUse := db.Stats().InUse; inUse != 0 {
			t.Errorf("expected 0 DB connections in use during instA Meta call, got %d", inUse)
		}
		// Once transport starts, the next worker cannot know whether Meta received the request.
		panic("simulated worker crash during dispatch")
	})

	instB.numbers["202"].now = func() time.Time { return time.Unix(clockB.Load(), 0).UTC() }
	instB.numbers["202"].eventLease = 5 * time.Second
	instB.numbers["202"].client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		if inUse := db.Stats().InUse; inUse != 0 {
			t.Errorf("expected 0 DB connections in use during instB retry Meta call, got %d", inUse)
		}
		sendsB.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.recovered"}]}`))}, nil
	})

	postTo := func(inst *whatsappWebhook, raw string) int {
		mac := hmac.New(sha256.New, []byte(inst.appSecret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		inst.receive(w, r, (*whatsappBot).process)
		return w.Code
	}

	raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222777","timestamp":"%d","id":"wamid.crash-1","type":"text","text":{"body":"hola"}}]}}]}]}`, baseTime.Unix())

	// Worker A commits the send intent and crashes in the transport.
	crashed := false
	func() {
		defer func() {
			if recover() != nil {
				crashed = true
			}
		}()
		_ = postTo(instA, raw)
	}()
	if !crashed {
		t.Fatal("expected simulated crash")
	}

	eventKey := instA.numbers["202"].digest("event", "wamid.crash-1")
	var state string
	if err := db.QueryRowContext(ctx, "SELECT state FROM whatsapp_events WHERE event_key=$1", eventKey).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "processing" {
		t.Fatalf("expected interrupted event state='processing', got %q", state)
	}

	// Simulate a webhook sender that stops redelivering as soon as it receives a 2xx response.
	// Early retry at T+2s (before lease expiry) must return retryable 503 (not 200) so the sender
	// keeps retrying until the lease expires at T+6s and the second worker completes the event without resending.
	var acked bool
	var earlyCode, recoveredCode int
	for _, attempt := range []struct {
		offset time.Duration
		code   *int
	}{
		{2 * time.Second, &earlyCode},
		{6 * time.Second, &recoveredCode},
	} {
		if acked {
			break
		}
		clockB.Store(baseTime.Add(attempt.offset).Unix())
		*attempt.code = postTo(instB, raw)
		if *attempt.code >= 200 && *attempt.code < 300 {
			acked = true
		}
	}
	if earlyCode != 503 {
		t.Fatalf("expected retryable 503 before lease expiry so sender does not stop, got %d", earlyCode)
	}
	if recoveredCode != 200 || !acked {
		t.Fatalf("expected 200 after lease expiry recovery, got %d (acked=%t)", recoveredCode, acked)
	}
	if sendsB.Load() != 0 {
		t.Fatalf("expected no second send after uncertain dispatch, got %d", sendsB.Load())
	}
	if err := db.QueryRowContext(ctx, "SELECT state FROM whatsapp_events WHERE event_key=$1", eventKey).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "completed" {
		t.Fatalf("expected recovered event state='completed', got %q", state)
	}

	// Subsequent retry after completion acknowledges 200 and does not re-send.
	clockB.Store(baseTime.Add(20 * time.Second).Unix())
	if code := postTo(instB, raw); code != 200 {
		t.Fatalf("post-completion duplicate returned %d", code)
	}
	if sendsB.Load() != 0 {
		t.Fatalf("expected completed event not to re-send, got %d", sendsB.Load())
	}
	if err := db.QueryRowContext(ctx, "SELECT state FROM whatsapp_receipts WHERE attempt=$1", eventKey).Scan(&state); err != nil || state != "unknown" {
		t.Fatal(state, err)
	}

	// A crash before the intent exists is safe to retry once the lease expires.
	unsent := instB.numbers["202"].digest("event", "wamid.unsent")
	if _, err := db.ExecContext(ctx, `INSERT INTO whatsapp_events(event_key,sent_at,state,claim_token,lease_until)
 VALUES($1,$2,'processing','crashed',$2)`, unsent, baseTime.Unix()); err != nil {
		t.Fatal(err)
	}
	before := strings.Replace(raw, "wamid.crash-1", "wamid.unsent", 1)
	if postTo(instB, before) != 200 || postTo(instB, before) != 200 || sendsB.Load() != 1 {
		t.Fatal("unsent recovery", sendsB.Load())
	}
}
