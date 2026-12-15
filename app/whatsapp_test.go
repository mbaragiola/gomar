package main

import (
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
	"testing"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

type whatsappTransport func(*http.Request) (*http.Response, error)

func (f whatsappTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func whatsappFixture(t *testing.T, verified bool) string {
	t.Helper()
	c := whatsappConfig{BusinessID: "101", PhoneNumberID: "202", Business: "fixture-bakery", Branch: "centro", Venue: "fiction-bakery-north", AppSecret: strings.Repeat("s", 32), VerifyToken: strings.Repeat("v", 32), AccessToken: strings.Repeat("x", 40), ChatKey: strings.Repeat("A", 42) + "E", SharedInboxVerified: verified}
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
				if r.Method != "POST" || r.URL.String() != "https://graph.facebook.com/v27.0/"+phone+"/messages" || r.Header.Get("Authorization") != "Bearer "+bot.cfg.AccessToken || json.NewDecoder(r.Body).Decode(&d) != nil || d.To != "111222333" || d.Text == nil {
					t.Fatal("wrong recipient or request")
				}
				replies = append(replies, d.Text.Body)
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
		b.ServeHTTP(w, r)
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
	post("8", "20/11 4", "202", "12:00")
	post("9", "12:00", "202", "confirmo")
	fail = true
	post("10", "confirmo Ana Pérez", "202", "todavía no está confirmada")
	fail = false
	post("10", "confirmo Ana Pérez", "202", "Ya recibimos")
	post("10", "confirmo Ana Pérez", "202", "")
	if _, err := db.ExecContext(ctx, "UPDATE reservation_public_branches SET enabled=false,revision=2"); err != nil {
		t.Fatal(err)
	}
	post("11", "mañana 4", "202", "no tomamos")
	fail = true
	post("12", "humano", "202", "equipo")
	fail = false
	post("13", "mañana 4", "202", "")
	var total, correct int
	if err := db.QueryRowContext(ctx, "SELECT count(*),count(*) FILTER (WHERE outlet_id=1 AND status='pending' AND guest_name='Ana Pérez') FROM reservation_requests").Scan(&total, &correct); err != nil || total != 1 || correct != 1 {
		t.Fatal(total, correct, err)
	}
}
