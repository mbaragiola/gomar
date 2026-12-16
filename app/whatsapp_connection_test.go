package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

func TestConnectionBinding(t *testing.T) {
	b := &whatsappBot{}
	live := b.number()
	b.cfg.TestNumber = true
	if string(live.binding) == string(b.number().binding) {
		t.Fatal("test reused live approval")
	}
}

func TestPostgresWhatsAppConnection(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.Exec(`INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
 INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true);
 INSERT INTO users(id,username,password,active,staff,superuser) VALUES(1,'admin','unused',true,false,false);
 INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES(1,1,1,'administration',true);
 INSERT INTO outlet_grants VALUES(1,1)`); err != nil {
		t.Fatal(err)
	}
	h, err := newWhatsApp(db, whatsappFixture(t, true))
	if err != nil {
		t.Fatal(err)
	}
	b := h.numbers["202"]
	a := &app{}
	h.configureMenus(a)
	change := func(outlet, action, code string) (connectionView, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		m, err := scopedMembership(tx, 1, 1, "")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("PUT", "/", nil).WithContext(ctx)
		req.SetPathValue("outlet", outlet)
		_, raw, err := a.connection(req, tx, m, []byte(fmt.Sprintf(`{"action":%q,"code":%q}`, action, code)))
		if err != nil {
			return connectionView{}, err
		}
		return raw.(connectionView), tx.Commit()
	}
	read := func() connectionView {
		v, err := readConnection(ctx, db, 1, b.number(), b.now())
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if _, err := change("2", "test", ""); err == nil {
		t.Fatal("other outlet")
	}
	b.cfg.PrivacyNoticeChecked = false
	if read().Action == "test" {
		t.Fatal("no privacy notice")
	}
	b.cfg.PrivacyNoticeChecked = true
	v, err := change("1", "test", "")
	if err != nil || v.Code == "" {
		t.Fatal(v, err)
	}
	code := v.Code
	sends := 0
	b.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		sends++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"messages":[{"id":"wamid.%d"}]}`, sends)))}, nil
	})
	guest := "111222331"
	post := func(id, text string, staff bool) {
		t.Helper()
		if err := b.connectedMessage(ctx, publicwhatsapp.Message{ID: id, Guest: guest, Text: text, Staff: staff, Sent: b.now()}); err != nil {
			t.Fatal(err)
		}
	}
	post("wrong", "hola", false)
	post("test", code, false)
	post("duplicate", code, false)
	if sends != 1 || read().State != "En revisión" {
		t.Fatal(read(), sends)
	}
	if _, err = change("1", "active", code); err == nil {
		t.Fatal("accepted alone")
	}
	if err = b.receipt(ctx, publicwhatsapp.Status{ID: "wamid.1", Recipient: guest, Timestamp: b.now().Unix(), State: "delivered"}); err != nil {
		t.Fatal(err)
	}
	post("echo", "respuesta", true)
	if _, err = change("1", "active", code); err == nil {
		t.Fatal("missing silence check")
	}
	post("after", "hola", false)
	if sends != 1 || read().Action != "active" {
		t.Fatal(read(), sends)
	}
	if _, err = change("1", "active", "stale"); err == nil {
		t.Fatal("stale approval")
	}
	if v, err = change("1", "active", code); err != nil || v.State != "Activo" {
		t.Fatal(v, err)
	}
	guest = "111222332"
	b.cfg.ConnectionOffline = true
	post("lost", "hola", false)
	if sends != 1 || read().State != "Necesita atención" || read().Action != "pause" {
		t.Fatal(read())
	}
	b.cfg.ConnectionOffline = false
	post("live", "hola", false)
	if sends != 2 {
		t.Fatal("recovery", sends)
	}
	b.cfg.ConnectionOffline = true
	h.configureMenus(a)
	if v, err = change("1", "pause", ""); err != nil || v.State != "Pausado" {
		t.Fatal(v, err)
	}
	b.cfg.ConnectionOffline = false
	h.configureMenus(a)
	if read().State != "Pausado" || read().Action != "test" {
		t.Fatal("outage pause did not survive recovery", read())
	}
	post("paused", "hola", false)
	if sends != 2 {
		t.Fatal("paused reply")
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM whatsapp_connection").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
