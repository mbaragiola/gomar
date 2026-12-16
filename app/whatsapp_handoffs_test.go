package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

func TestPostgresWhatsAppHandoffs(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.ExecContext(ctx, `INSERT INTO reservation_public_businesses VALUES ('fixture-bakery',1,'Bakery');
 INSERT INTO reservation_public_branches VALUES ('fixture-bakery','centro',1,1,'fiction-bakery-north',1,true);
 INSERT INTO users(id,username,password,active,staff,superuser) VALUES (1,'first','unused',true,false,false),(2,'second','unused',true,false,false);
 INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES (1,1,1,'administration',true),(2,2,1,'administration',true);
 INSERT INTO outlet_grants VALUES (1,1),(2,1)`); err != nil {
		t.Fatal(err)
	}
	b, err := loadWhatsAppNumber(db, whatsappFixture(t, true))
	if err != nil {
		t.Fatal(err)
	}
	b.client.Transport = whatsappTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.test"}]}`))}, nil
	})
	now := time.Now()
	post := func(id, text string, offset int, staff bool) {
		t.Helper()
		if err := b.process(ctx, publicwhatsapp.Message{Guest: "111222331", Text: text, ID: id, Sent: now.Add(time.Duration(offset) * time.Second), Staff: staff}); err != nil {
			t.Fatal(err)
		}
	}
	post("one", "0", 0, false)
	post("one", "0", 0, false)
	post("two", "humano", 1, false)
	var id string
	var n int
	if err = db.QueryRow("SELECT id,count(*) OVER() FROM whatsapp_handoffs WHERE answered IS NULL").Scan(&id, &n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	mutate := func(user int64, action string, revision int) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		m, err := scopedMembership(tx, user, 1, "")
		if err != nil {
			return err
		}
		r := httptest.NewRequest("POST", "/", nil).WithContext(ctx)
		r.SetPathValue("outlet", "1")
		_, _, err = staffRequests(r, tx, m, []byte(fmt.Sprintf(`{"id":%q,"action":%q,"revision":%d}`, id, action, revision)))
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	results := make(chan error, 2)
	for user := int64(1); user <= 2; user++ {
		go func() { results <- mutate(user, "claim", 1) }()
	}
	one, two := <-results, <-results
	if (one == nil) == (two == nil) {
		t.Fatal(one, two)
	}
	if err = mutate(1, "release", 2); err != nil {
		t.Fatal(err)
	}
	if err = mutate(2, "claim", 3); err != nil {
		t.Fatal(err)
	}
	post("late", "", -2, true)
	post("echo", "", 5, true)
	var seconds int64
	if err = db.QueryRow("SELECT answered-requested FROM whatsapp_handoffs").Scan(&seconds); err != nil || seconds != 5 {
		t.Fatal(seconds, err)
	}
	if err = mutate(2, "close", 5); err != nil {
		t.Fatal(err)
	}
	var paused bool
	if err = db.QueryRow("SELECT human FROM whatsapp_chats").Scan(&paused); err != nil || !paused {
		t.Fatal(paused, err)
	}
	post("restart", "bot", 6, false)
	if err = db.QueryRow("SELECT human FROM whatsapp_chats").Scan(&paused); err != nil || paused {
		t.Fatal(paused, err)
	}

	if _, err = db.ExecContext(ctx, `INSERT INTO whatsapp_handoffs(id,outlet,chat_key,suffix,requested)
 SELECT gen_random_uuid(),o.record_id,sha256(convert_to('guest'||i,'UTF8')),lpad(i::text,4,'0'),$1::bigint+i
 FROM outlets o CROSS JOIN generate_series(1,101) i WHERE o.id=1`, now.Unix()-200); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	m, err := scopedMembership(tx, 1, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int{0, 100} {
		r := httptest.NewRequest("GET", fmt.Sprintf("/?offset=%d", offset), nil).WithContext(ctx)
		r.SetPathValue("outlet", "1")
		_, out, err := staffRequests(r, tx, m, nil)
		if err != nil {
			t.Fatal(err)
		}
		page := out.(staffRequestPage)
		if page.Waiting != 101 || page.Total != 102 || len(page.Items) != min(100, 102-offset) || page.Items[0].Suffix != fmt.Sprintf("%04d", offset+1) {
			t.Fatal("wrong queue page", offset, page.Waiting, page.Total, len(page.Items))
		}
	}
}
