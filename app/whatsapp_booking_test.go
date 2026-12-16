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
	"strings"
	"testing"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

func TestBookingNoticeWindow(t *testing.T) {
	now := time.Date(2030, 11, 21, 1, 0, 0, 0, time.UTC)
	if !eligibleReply(now, now.Unix()-60) || eligibleReply(now, 0) || eligibleReply(now, now.Unix()+1) || eligibleReply(now, now.Unix()-86400) || eligibleReply(now, now.Unix()-86399) {
		t.Fatal("reply window")
	}
	if bookingExpiry(now).Format(time.RFC3339) != "2031-02-18T00:00:00-03:00" {
		t.Fatal(bookingExpiry(now))
	}
}

func TestPostgresWhatsAppBookingNotice(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
 INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true);
 INSERT INTO users(id,username,password,active,staff,superuser) VALUES(1,'admin','unused',true,false,false);
 INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES(1,1,1,'administration',true);
 INSERT INTO outlet_grants VALUES(1,1)`)
	h, err := newWhatsApp(db, whatsappFixture(t, true))
	if err != nil {
		t.Fatal(err)
	}
	a := &app{db: db}
	h.configureMenus(a)
	b := h.numbers["202"]
	now := time.Date(2030, 11, 19, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return now }
	exec(`INSERT INTO whatsapp_connection(outlet,binding,phase,changed,author)
 SELECT o.record_id,$1,'active',1,u.record_id FROM outlets o,users u WHERE o.id=1`, b.number().binding)
	var sends []publicwhatsapp.Draft
	b.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		var d publicwhatsapp.Draft
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			t.Fatal(err)
		}
		if !(d.Type == "text" && d.Text != nil || d.Type == "interactive" && d.Interactive != nil && d.Interactive.Type == "list") {
			t.Fatal("unexpected template or payload")
		}
		sends = append(sends, d)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"messages":[{"id":"wamid.%d"}]}`, len(sends))))}, nil
	})
	book := func(guest string) string {
		for i, text := range []string{"mañana 2", "12:00", "confirmo Ana Pérez"} {
			if err := b.process(ctx, publicwhatsapp.Message{Guest: guest, Text: text, ID: fmt.Sprintf("wamid.%s.%d", guest, i), Sent: now}); err != nil {
				t.Fatal(err)
			}
			last := sends[len(sends)-1]
			if i == 1 && (last.Interactive == nil || !strings.Contains(last.Interactive.Body.Text, strings.ReplaceAll(bookingConsent, "{restaurante}", "Bakery North"))) {
				t.Fatal("missing notice")
			}
		}
		var id string
		if err := db.QueryRow(`SELECT replace(reservation::text,'-','') FROM whatsapp_booking_links WHERE chat=$1 AND recipient<>$2`, b.digest("chat", guest), []byte(guest)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := book("111222333")
	second := book("111222444")
	third := book("111222555")
	bookedAt := now
	if id == second {
		t.Fatal("matched by name")
	}
	request := func(method, review, outlet string) *http.Request {
		r := httptest.NewRequest(method, "/", strings.NewReader(fmt.Sprintf(`{"review":%q}`, review))).WithContext(ctx)
		r.SetPathValue("entity", "1")
		r.SetPathValue("outlet", outlet)
		r.SetPathValue("id", id)
		return r
	}
	preview := func() bookingNotice {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		v, err := a.readNotice(request("GET", "", "1"), tx, 1)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	approve := func(review, outlet string) error {
		return a.approveNotice(httptest.NewRecorder(), request("POST", review, outlet), user{id: 1})
	}
	exec("UPDATE reservation_requests SET status='confirmed',table_label='Mesa 1' WHERE id=$1", id)
	v := preview()
	if v.Review == "" || !strings.Contains(v.Text, "Bakery North para el 20/11/2030 a las 12:00 (2 personas) está confirmada") {
		t.Fatal(v.Text, v.Status)
	}
	before := len(sends)
	if approve(v.Review, "2") == nil {
		t.Fatal("other outlet")
	}
	exec("UPDATE memberships SET role='read_only'")
	if approve(v.Review, "1") == nil {
		t.Fatal("wrong role")
	}
	exec("UPDATE memberships SET role='administration'")
	exec("UPDATE whatsapp_connection SET phase='pause'")
	if approve(v.Review, "1") == nil {
		t.Fatal("paused number")
	}
	exec("UPDATE whatsapp_connection SET phase='active'")
	now = now.Add(24 * time.Hour)
	if err = b.enqueue(ctx, publicwhatsapp.Message{ID: "echo", Guest: "111222333", Sent: now, Text: "hola", Staff: true}); err != nil {
		t.Fatal(err)
	}
	if preview().Review != "" || approve(v.Review, "1") == nil || len(sends) != before {
		t.Fatal("late approval")
	}
	if err = b.enqueue(ctx, publicwhatsapp.Message{ID: "new", Guest: "111222333", Sent: now, Text: "hola"}); err != nil {
		t.Fatal(err)
	}
	if approve(v.Review, "1") == nil {
		t.Fatal("stale review after new inbound")
	}
	v = preview()
	next := publicwhatsapp.Message{ID: "same-second", Guest: "111222333", Sent: now, Text: "otra consulta"}
	if err = b.enqueue(ctx, next); err != nil {
		t.Fatal(err)
	}
	fresh := preview()
	if fresh.Review == "" || fresh.Review == v.Review {
		t.Error("distinct message in the same second must change the review")
	} else if approve(v.Review, "1") == nil {
		t.Fatal("accepted stale approval")
	}
	if err = b.enqueue(ctx, next); err != nil {
		t.Fatal(err)
	}
	if preview().Review != fresh.Review {
		t.Fatal("duplicate delivery changed the review")
	}
	v = fresh
	if err = approve(v.Review, "1"); err != nil {
		t.Fatal(err)
	}
	if approve(v.Review, "1") == nil || len(sends) != before+1 || sends[before].To != "111222333" || sends[before].Text == nil || sends[before].Text.Body != v.Text {
		t.Fatal("duplicate or wrong guest")
	}
	exec("UPDATE whatsapp_receipts SET state='failed' WHERE attempt=$1", v.attempt)
	if !strings.Contains(preview().Status, "No se pudo entregar") {
		t.Fatal("missing failure")
	}
	exec("UPDATE reservation_requests SET status='cancelled',table_label=NULL WHERE id=$1", id)
	if approve(v.Review, "1") == nil || preview().Review == "" {
		t.Fatal("decision change")
	}
	if err = b.enqueue(ctx, publicwhatsapp.Message{ID: "stop", Guest: "111222333", Sent: now, Text: " BAJA "}); err != nil {
		t.Fatal(err)
	}
	if preview().Review != "" || sends[len(sends)-1].Text == nil || !strings.Contains(sends[len(sends)-1].Text.Body, "eliminamos") {
		t.Fatal("opt out")
	}
	count := func(want int) {
		t.Helper()
		var n int
		if err := db.QueryRow("SELECT count(*) FROM whatsapp_booking_links").Scan(&n); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	id = third
	now = bookedAt
	exec("UPDATE reservation_requests SET status='confirmed',table_label='Mesa 1' WHERE id=$1", id)
	if preview().Review == "" {
		t.Fatal("missing link before delayed opt-out")
	}
	sent := now.Add(time.Minute)
	now = sent.Add(23*time.Hour + time.Minute)
	before = len(sends)
	raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222555","timestamp":"%d","id":%q,"type":"text","text":{"body":%q}}]}}]}]}`, sent.Unix(), "wamid.late", "BAJA")
	mac := hmac.New(sha256.New, []byte(h.appSecret))
	mac.Write([]byte(raw))
	req := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if len(sends) != before {
		t.Fatal("replied to delayed opt-out")
	}
	if err = b.enqueue(ctx, publicwhatsapp.Message{ID: "later", Guest: "111222555", Sent: now, Text: "hola"}); err != nil {
		t.Fatal(err)
	}
	if preview().Review != "" {
		t.Error("greeting enabled approval after delayed opt-out")
	}
	count(1)
	expiry := bookingExpiry(bookedAt.AddDate(0, 0, 1))
	if err = a.pruneBookingLinks(ctx, expiry.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	count(1)
	if err = a.pruneBookingLinks(ctx, expiry); err != nil {
		t.Fatal(err)
	}
	count(0)
}
