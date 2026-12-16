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

func TestWhatsAppStatusParser(t *testing.T) {
	raw := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"statuses":[{"id":"wamid.id","recipient_id":"123","status":"read","timestamp":"123"},{"id":"wamid.id","recipient_id":"123","status":"bogus","timestamp":"123"}]}}]}]}`)
	events := publicwhatsapp.Statuses(raw)
	if len(events) != 1 || events[0].State != "read" || events[0].Business != "101" || events[0].Phone != "202" || len(publicwhatsapp.Messages(raw)) != 0 {
		t.Fatal(events)
	}
}

func TestPostgresWhatsAppReceipts(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
 INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true)`); err != nil {
		t.Fatal(err)
	}
	h, err := newWhatsApp(db, whatsappFixture(t, true))
	if err != nil {
		t.Fatal(err)
	}
	b := h.numbers["202"]
	event := b.digest("event", "fixture")
	post := func(phone, to, id, callback, state string) {
		t.Helper()
		raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":%q},"statuses":[{"id":%q,"recipient_id":%q,"status":%q,"timestamp":"%d","biz_opaque_callback_data":%q}]}}]}]}`, phone, id, to, state, time.Now().Unix(), callback)
		mac := hmac.New(sha256.New, []byte(h.appSecret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	check := func(want string) {
		t.Helper()
		var got string
		if err := db.QueryRow("SELECT state FROM whatsapp_receipts WHERE attempt=$1", event).Scan(&got); err != nil || want != got {
			t.Fatal(want, got, err)
		}
	}
	sends := 0
	b.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		sends++
		var draft publicwhatsapp.Draft
		if json.NewDecoder(r.Body).Decode(&draft) != nil || draft.Callback != hex.EncodeToString(event) {
			t.Fatal("missing callback")
		}
		check("unknown")
		post("303", "123", "wamid.a", draft.Callback, "read")
		post("202", "124", "wamid.a", draft.Callback, "read")
		check("unknown")
		post("202", "123", "wamid.a", draft.Callback, "failed")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.a"}]}`))}, nil
	})
	for i := 0; i < 2; i++ {
		if err = b.sendReply(ctx, event, "123", "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	post("202", "123", "wamid.other", hex.EncodeToString(event), "read")
	post("202", "123", "wamid.a", "", "sent")
	check("failed")
	post("202", "123", "wamid.a", "", "delivered")
	check("delivered")
	for _, state := range []string{"read", "read", "delivered", "failed", "sent"} {
		post("202", "123", "wamid.a", "", state)
	}
	check("read")
	var count int
	if err = db.QueryRow("SELECT (SELECT count(*) FROM whatsapp_chats)+(SELECT count(*) FROM reservation_requests)").Scan(&count); err != nil || count != 0 || sends != 1 {
		t.Fatal(count, sends, err)
	}
	for _, tc := range []struct {
		status int
		want   string
	}{{400, "failed"}, {503, "unknown"}, {200, "unknown"}} {
		event = b.digest("event", fmt.Sprintf("response-%d", tc.status))
		sends = 0
		b.client.Transport = whatsappTransport(func(*http.Request) (*http.Response, error) {
			sends++
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(`{"error":{"code":100}}`))}, nil
		})
		if b.sendReply(ctx, event, "123", "fixture") == nil {
			t.Fatal("expected send error")
		}
		check(tc.want)
		if err = b.sendReply(ctx, event, "123", "fixture"); err != nil || sends != 1 {
			t.Fatal("repeated dispatch", sends, err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	summary, err := deliverySummary(ctx, tx, 1)
	if err != nil || summary.Failed != 1 || summary.Unknown != 2 || summary.Read != 1 {
		t.Fatal(summary, err)
	}
}
