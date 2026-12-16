package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

func TestWhatsAppQueueCipher(t *testing.T) {
	b := whatsappBot{}
	cipher, err := b.queueCipher()
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("private guest input")
	encrypted := cipher.Seal(nil, nil, data, []byte("one"))
	if bytes.Contains(encrypted, data) {
		t.Fatal("plaintext")
	}
	if _, err = cipher.Open(nil, nil, encrypted, []byte("two")); err == nil {
		t.Fatal("wrong event accepted")
	}
}

func TestPostgresWhatsAppQueue(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery'),('fixture-cafe',2,'Cafe');
 INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true),('fixture-cafe','centro',2,3,'fiction-cafe-east',1,true)`); err != nil {
		t.Fatal(err)
	}
	path := whatsappFixture(t, true)
	h, err := newWhatsApp(db, path)
	if err != nil {
		t.Fatal(err)
	}
	b := h.numbers["202"]
	if _, err = db.Exec(`INSERT INTO users(id,username,password,active,staff,superuser) VALUES(88,'tester','unused',true,false,false)`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO whatsapp_connection(outlet,binding,phase,changed,author) SELECT o.record_id,$1,'active',0,u.record_id FROM outlets o,users u WHERE o.id=1 AND u.id=88`, b.number().binding); err != nil {
		t.Fatal(err)
	}
	var sends atomic.Int32
	transport := whatsappTransport(func(r *http.Request) (*http.Response, error) {
		sends.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.synthetic"}]}`))}, nil
	})
	b.client.Transport = transport
	now := time.Now()
	post := func(id, text string) {
		t.Helper()
		raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222331","timestamp":"%d","id":%q,"type":"text","text":{"body":%q}}]}}]}]}`, now.Unix(), id, text)
		mac := hmac.New(sha256.New, []byte(h.appSecret))
		mac.Write([]byte(raw))
		req := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(raw)).WithContext(ctx)
		req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	b.now = func() time.Time { return now }
	post("wamid.expired", "hola")
	b.now = func() time.Time { return now.Add(31 * time.Minute) }
	if res, err := db.ExecContext(ctx, expireWhatsAppQueue, b.now().Unix()); err != nil {
		t.Fatal(err)
	} else if n, _ := res.RowsAffected(); n != 1 {
		t.Fatal("expected one expired job", n)
	}
	post("wamid.expired", "hola")
	var replayed bool
	if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM whatsapp_queue)").Scan(&replayed); err != nil || replayed {
		t.Fatal("expired callback requeued", err)
	}
	b.now = time.Now
	post("wamid.start", "3")
	post("wamid.start", "3")
	post("wamid.next", "IA mañana para cuatro")
	var n int
	if err = db.QueryRow("SELECT count(*) FROM whatsapp_queue").Scan(&n); err != nil || n != 2 || sends.Load() != 0 {
		t.Fatal(n, err, sends.Load())
	}
	// A restart must wait for a crashed worker's lease without passing it.
	if _, err = db.Exec("UPDATE whatsapp_queue SET available=$1 WHERE id=(SELECT min(id) FROM whatsapp_queue)", now.Add(time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	if ok, err := b.runQueued(ctx); ok || err != nil {
		t.Fatal("overtook an active lease", ok, err)
	}
	if _, err = db.Exec("UPDATE whatsapp_queue SET available=0"); err != nil {
		t.Fatal(err)
	}
	b, err = loadWhatsAppNumber(db, path)
	if err != nil {
		t.Fatal(err)
	}
	b.openAIKey = "synthetic"
	seedAIBudget(t, b)
	b.client.Transport = transport
	run := func(bot *whatsappBot, want bool) {
		t.Helper()
		if ok, err := bot.runQueued(ctx); err != nil || ok != want {
			t.Fatal(ok, err)
		}
	}
	run(b, true)
	entered, release := make(chan struct{}), make(chan struct{})
	b.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.openai.com" {
			return transport(r)
		}
		close(entered)
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"usage":{"prompt_tokens":100,"completion_tokens":25},"choices":[{"message":{"content":"{\"intent\":\"availability\",\"date\":\"2030-11-20\",\"people\":4}"}}]}`))}, nil
	})
	done := make(chan error, 1)
	go func() { _, err := b.runQueued(ctx); done <- err }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatal("expected slow provider", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	post("wamid.later", "hola")
	run(b, false)
	other, err := loadWhatsAppNumber(db, path)
	if err != nil {
		t.Fatal(err)
	}
	other.cfg.Business, other.cfg.Venue, other.cfg.PhoneNumberID = "fixture-cafe", "fiction-cafe-east", "404"
	other.client.Transport = transport
	if _, err = db.Exec(`INSERT INTO whatsapp_connection(outlet,binding,phase,changed,author) SELECT o.record_id,$1,'active',0,u.record_id FROM outlets o,users u WHERE o.id=3 AND u.id=88`, other.number().binding); err != nil {
		t.Fatal(err)
	}
	if err = other.enqueue(ctx, publicwhatsapp.Message{Guest: "123456789", Text: "hola", ID: "wamid.idle", Sent: now}); err != nil {
		t.Fatal(err)
	}
	run(other, true)
	if err = b.enqueue(ctx, publicwhatsapp.Message{Guest: "111222331", Staff: true, ID: "wamid.staff", Sent: now}); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	run(b, true)
	run(b, false)
	if sends.Load() != 2 {
		t.Fatal("stale dispatch", sends.Load())
	}
}
