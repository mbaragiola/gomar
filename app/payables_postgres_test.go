package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPostgresPayableCrossOutletSettlement(t *testing.T) {
	ctx, db := testPostgresDB(t)
	var hasSchema bool
	if err := db.QueryRowContext(ctx, `SELECT to_regnamespace('gomar') IS NOT NULL`).Scan(&hasSchema); err != nil || hasSchema {
		t.Fatalf("requires empty QA database: schema present=%t: %v", hasSchema, err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	const password = "synthetic-accounting-password"
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id,username,password,active,staff,superuser)
       VALUES (1,'fixture-accountant',$1,TRUE,FALSE,FALSE),(2,'fixture-outlet-owner',$1,TRUE,FALSE,FALSE)`, encodePassword(password)); err != nil {
		t.Fatal(err)
	}
	const fixture = `
    INSERT INTO entities(id,name,cuit,active) VALUES (1,'Fixture Entity','00000000000',TRUE);
    INSERT INTO outlets(id,entity_id,name,active) VALUES (1,1,'Fixture A',TRUE),(2,1,'Fixture B',TRUE);
    INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES (1,1,1,'accounting',TRUE),(2,2,1,'administration',TRUE);
    INSERT INTO outlet_grants VALUES (1,1),(1,2),(2,1),(2,2);
    INSERT INTO suppliers(id,entity_id,name,cuit,active) VALUES (1,1,'Synthetic Supplier','00000000001',TRUE);
    INSERT INTO documents(id,entity_id,outlet_id,supplier_id,issuer_cuit,document_type,letter,
      point_of_sale,number,issue_date,due_date,currency,total_minor,description,status,revision,created_at,updated_at)
    VALUES (1,1,2,1,'00000000001','invoice','A',1,1,'2026-11-01','2026-11-11','ARS',10000,'','reviewed',1,
      '2026-11-01T00:00:00Z','2026-11-01T00:00:00Z');`
	if _, err := db.ExecContext(ctx, fixture); err != nil {
		t.Fatal(err)
	}
	a := &app{db: db, host: "example.com", payablesClock: func() time.Time { return time.Date(2026, 11, 20, 15, 30, 2, 654321000, time.UTC) }}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	a.privateRoot = root
	handler := a.routes()
	var cookies []*http.Cookie
	invoke := func(r *http.Request) *httptest.ResponseRecorder {
		r = r.WithContext(ctx)
		for _, c := range cookies {
			r.AddCookie(c)
			if c.Name == "csrftoken" {
				r.Header.Set("X-CSRFToken", c.Value)
			}
		}
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, r)
		return result
	}
	bootstrap := invoke(httptest.NewRequest("GET", "/api/v1/auth/csrf", nil))
	if bootstrap.Code != 200 {
		t.Fatalf("CSRF bootstrap status=%d", bootstrap.Code)
	}
	cookies = bootstrap.Result().Cookies()
	login := invoke(httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"usuario":"fixture-accountant","clave":`+fmt.Sprintf("%q", password)+`}`)))
	if login.Code != 200 {
		t.Fatalf("synthetic login status=%d: %s", login.Code, login.Body)
	}
	cookies = login.Result().Cookies()
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/entities/1"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		return invoke(r)
	}
	check := func(response *httptest.ResponseRecorder, status int) *httptest.ResponseRecorder {
		t.Helper()
		if response.Code != status {
			t.Fatalf("status=%d want=%d body=%s", response.Code, status, response.Body)
		}
		return response
	}
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return check(request(method, path, body), status)
	}
	decode := func(r *httptest.ResponseRecorder, target any) {
		t.Helper()
		if err := json.Unmarshal(r.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	var payable payableDetailView
	decode(call("POST", "/documents/1/payable", `{"motivo":"Alta sintética"}`, 201), &payable)
	if payable.Balance != "100.00" || payable.State != "open" {
		t.Fatalf("unexpected initial balance: %+v", payable)
	}
	call("POST", "/documents/1/payable", `{"motivo":"Alta duplicada"}`, 409)
	call("GET", "/payables?due_from=2026-11-01&due_to=2026-11-15&outlet_id=2&supplier_id=1&currency=ARS&state=open", "", 200)
	const bodyTemplate = `{"outlet_id":%d,"supplier_id":1,"moneda":"ARS","total":"60.00","metodo":"cash"}`
	drafts := make([]paymentDetailView, 2)
	for i := range drafts {
		decode(call("POST", "/payments", fmt.Sprintf(bodyTemplate, i+1), 201), &drafts[i])
		if drafts[i].ID < 1 || drafts[i].Status != "draft" || drafts[i].Key == "" {
			t.Fatal("draft missing identity")
		}
	}
	for _, route := range []string{"/documents", "/payables", "/payments"} {
		call("GET", route+"?limit=51", "", 422)
		var page []struct {
			ID int64 `json:"id"`
		}
		decode(call("GET", route+"?limit=1", "", 200), &page)
		if len(page) != 1 {
			t.Fatalf("%s first page: %+v", route, page)
		}
		first := page[0].ID
		decode(call("GET", route+"?limit=1&offset=1", "", 200), &page)
		if route == "/payments" {
			if first != drafts[1].ID || len(page) != 1 || page[0].ID != drafts[0].ID {
				t.Fatalf("tied payment order: %d %+v", first, page)
			}
		} else if len(page) != 0 {
			t.Fatalf("%s repeated row: %+v", route, page)
		}
	}
	path := func(i int) string { return fmt.Sprintf("/payments/%d", drafts[i].ID) }
	paymentApply := func(i int) string {
		return fmt.Sprintf(`{"idempotency_key":%q,"aplicaciones":[{"payable_id":%d,"importe":"60.00"}]}`, drafts[i].Key, payable.ID)
	}
	// Ensures two different payment outlets compete for one invoice in the
	// same entity. The first consumes 60; the second must observe only 40.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := lockPostgresEntity(ctx, tx, 1); err != nil {
		t.Fatal(err)
	}
	type result struct {
		index    int
		response *httptest.ResponseRecorder
	}
	results := make(chan result, 2)
	for i := range drafts {
		go func() { results <- result{i, request("POST", path(i)+"/post", paymentApply(i))} }()
	}
	deadline := time.Now().Add(5 * time.Second)
	for db.Stats().InUse < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if db.Stats().InUse < 3 {
		t.Fatal("did not observe both pooled AP request transactions")
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	winner, loser := -1, -1
	var winnerReceipt string
	for range 2 {
		select {
		case result := <-results:
			switch result.response.Code {
			case http.StatusOK:
				winner = result.index
				winnerReceipt = result.response.Body.String()
			case http.StatusUnprocessableEntity:
				if !strings.Contains(result.response.Body.String(), "El importe aplicado supera el saldo") {
					t.Fatalf("unexpected payment refusal: %s", result.response.Body)
				}
				loser = result.index
			default:
				t.Fatalf("unexpected payment status=%d: %s", result.response.Code, result.response.Body)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if winner < 0 || loser < 0 || winner == loser {
		t.Fatal("expected one settlement and one refusal")
	}
	if replay := call("POST", path(winner)+"/post", paymentApply(winner), 200).Body.String(); replay != winnerReceipt {
		t.Fatal("exact retry changed the receipt")
	}
	var partial payableDetailView
	payableURL := fmt.Sprintf("/payables/%d", payable.ID)
	decode(call("GET", payableURL, "", 200), &partial)
	if partial.Balance != "40.00" || partial.State != "partial" {
		t.Fatalf("unexpected balance: %+v", partial)
	}
	totals, err := a.summarizeOutstandingPayables(ctx, user{id: 1}, 1, 2)
	if err != nil || len(totals.Totals) != 1 || totals.Totals[0].OutstandingMinor != 4000 || totals.Totals[0].OverdueMinor != 4000 {
		t.Fatalf("unexpected summary: %+v (%v)", totals, err)
	}
	call("GET", "/payments", "", 200)
	const pngType = "image/png"
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	receiptURL := path(winner) + "/receipt"
	upload := func() *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="archivo"; filename="synthetic.png"`},
			"Content-Type":        {pngType},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(picture.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/v1/entities/1"+receiptURL, &body)
		r.Header.Set("Content-Type", w.FormDataContentType())
		return invoke(r)
	}
	check(upload(), 201)
	check(upload(), 409)
	downloaded := call("GET", receiptURL, "", 200)
	if !bytes.Equal(downloaded.Body.Bytes(), picture.Bytes()) || downloaded.Header().Get("Content-Type") != pngType {
		t.Fatal("backing private receipt differs from synthetic upload")
	}

	admin := postgresTestCookies(t, handler, "fixture-outlet-owner", password)
	setActive := func(outlet int, active bool) {
		t.Helper()
		name := map[int]string{1: "Fixture A", 2: "Fixture B"}[outlet]
		r := httptest.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("http://example.com/api/v1/entities/1/outlets/%d", outlet),
			strings.NewReader(fmt.Sprintf(`{"nombre":%q,"activa":%t}`, name, active)))
		r.Header.Set("Content-Type", "application/json")
		for _, c := range admin {
			r.AddCookie(c)
			if c.Name == "csrftoken" {
				r.Header.Set("X-CSRFToken", c.Value)
			}
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		check(rec, 200)
	}
	call("PUT", "/outlets/2", `{"nombre":"Fixture B","activa":false}`, 403)
	setActive(2, false)
	var archived []payableView
	decode(call("GET", "/payables?outlet_id=2", "", 200), &archived)
	if len(archived) != 1 || !archived[0].Archived || archived[0].Balance != "40.00" {
		t.Fatalf("archived outstanding amount missing: %+v", archived)
	}
	var historicalPayable payableDetailView
	decode(call("GET", payableURL, "", 200), &historicalPayable)
	if !historicalPayable.Archived || len(historicalPayable.Movements) != 2 {
		t.Fatalf("archived ledger missing: %+v", historicalPayable)
	}
	var historicalPayment paymentDetailView
	decode(call("GET", path(winner), "", 200), &historicalPayment)
	if !historicalPayment.Archived || historicalPayment.Key != "" || len(historicalPayment.Allocations) != 1 {
		t.Fatalf("archived payment was not read-only: %+v", historicalPayment)
	}
	call("GET", receiptURL, "", 404)
	check(upload(), 404)
	call("POST", path(winner)+"/reverse", `{"motivo":"Archived reversal attempt"}`, 404)
	call("POST", path(winner)+"/post", paymentApply(winner), 404)
	call("POST", path(loser)+"/post", paymentApply(loser), 404)
	call("POST", "/payments", fmt.Sprintf(bodyTemplate, 2), 404)
	if _, err := db.ExecContext(ctx, "DELETE FROM outlet_grants WHERE membership_id=1 AND outlet_id=2"); err != nil {
		t.Fatal(err)
	}
	call("GET", payableURL, "", 404)
	call("GET", path(winner), "", 404)
	var scoped []paymentView
	decode(call("GET", "/payments?limit=1", "", 200), &scoped)
	// The settlement includes an invoice from the revoked outlet even if
	// the payment itself was recorded at the remaining outlet.
	if loser == 0 && (len(scoped) != 1 || scoped[0].ID != drafts[loser].ID) || loser == 1 && len(scoped) != 0 {
		t.Fatalf("unexpected payment page after grant removal: %+v", scoped)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO outlet_grants VALUES(1,2)"); err != nil {
		t.Fatal(err)
	}
	setActive(1, false)
	call("GET", "/payables", "", 200)
	call("GET", path(winner), "", 200)
	call("POST", path(winner)+"/reverse", `{"motivo":"Frozen Treasury"}`, 403)
	call("GET", receiptURL, "", 403)
	setActive(1, true)
	setActive(2, true)
	if resumed := call("GET", receiptURL, "", 200); !bytes.Equal(resumed.Body.Bytes(), picture.Bytes()) {
		t.Fatal("receipt data changed through closure and reactivation")
	}
	call("POST", path(winner)+"/reverse", `{"motivo":"Reversión sintética"}`, 201)
	var restored payableDetailView
	decode(call("GET", payableURL, "", 200), &restored)
	if restored.Balance != "100.00" || restored.State != "open" {
		t.Fatalf("unexpected restored balance: %+v", restored)
	}
	var allocations, ledger, events, receipts, stillDraft int
	err = db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM ap_allocations),(SELECT count(*) FROM ap_ledger),
        (SELECT count(*) FROM ap_financial_events),(SELECT count(*) FROM ap_receipts),(SELECT count(*) FROM ap_payments WHERE status='draft')`).
		Scan(&allocations, &ledger, &events, &receipts, &stillDraft)
	if err != nil || allocations != 2 || ledger != 3 || events != 6 || receipts != 1 || stillDraft != 1 {
		t.Fatalf("wrong history after rollback/retry/reversal: allocations=%d ledger=%d events=%d receipts=%d drafts=%d err=%v", allocations, ledger, events, receipts, stillDraft, err)
	}

	// Imported payment timestamps can have finer precision than native writes.
	var ids [2]int64
	for i, stamp := range []string{"2026-12-01T00:00:00.123456200Z", "2026-12-01T00:00:00.123456100Z"} {
		err := db.QueryRowContext(ctx, `INSERT INTO ap_payments(entity_id,outlet_id,supplier_id,currency,total_minor,
			method,reference,status,kind,reversal_reason,created_by_id,created_at,post_key,record_id)
			VALUES(1,1,1,'ARS',100,'cash','','draft','payment','',1,$1,$2,$3) RETURNING id`,
			stamp, randomToken(), newRecordUUIDv7(a.payablesClock())).Scan(&ids[i])
		if err != nil {
			t.Fatal(err)
		}
	}
	var full, first, second []paymentView
	decode(call("GET", "/payments?limit=2", "", 200), &full)
	decode(call("GET", "/payments?limit=1", "", 200), &first)
	decode(call("GET", "/payments?limit=1&offset=1", "", 200), &second)
	if len(full) != 2 || len(first) != 1 || len(second) != 1 ||
		full[0].ID != ids[0] || full[1].ID != ids[1] ||
		first[0].ID != full[0].ID || second[0].ID != full[1].ID {
		t.Fatalf("nanosecond payment order: full=%+v first=%+v second=%+v", full, first, second)
	}
}

func TestPostgresPaymentChronologyUpgrade(t *testing.T) {
	ctx, db := testPostgresDB(t)
	previous := slices.Index(postgresMigrationNames, "089_payment_chronology.sql")
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users(id,username,password,active,staff,superuser) VALUES (1,'fixture','unused',TRUE,FALSE,FALSE);
		INSERT INTO entities(id,name,cuit,active) VALUES (1,'Fixture','00000000001',TRUE),(2,'Other','00000000002',TRUE);
		INSERT INTO outlets(id,entity_id,name,active) VALUES (1,1,'A',TRUE),(2,1,'B',TRUE),(3,2,'Other',TRUE);
		INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES (1,1,1,'accounting',TRUE);
		INSERT INTO outlet_grants VALUES (1,1);
		INSERT INTO suppliers(id,entity_id,name,cuit,active) VALUES (1,1,'Supplier','00000000003',TRUE),(2,2,'Other','00000000004',TRUE);
		INSERT INTO ap_payments(id,entity_id,outlet_id,supplier_id,currency,total_minor,method,reference,
			status,kind,reversal_reason,created_by_id,created_at,post_key)
		SELECT id,business,outlet,business,'ARS',100,'cash','','draft','payment','',1,stamp,'key-'||id FROM (VALUES
			(1,1,1,'2026-11-30T21:00:00.123456200-03:00'),
			(2,1,1,'2026-12-01T00:00:00.123456100Z'),
			(3,1,1,'2026-12-01T01:00:00.1234562+01:00'),
			(4,1,1,'2026-12-01T00:00:00Z'),
			(5,1,1,'2026-02-30T00:00:00Z'),
			(6,1,1,'2026-12-02'),
			(7,1,2,'2026-12-03T00:00:00Z'),
			(8,2,3,'2026-12-04T00:00:00Z')
		) imported(id,business,outlet,stamp)`); err != nil {
		t.Fatal(err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// Hidden newer rows must not consume slots. Equivalent instants and
	// unrecognized values use descending IDs as the final tie-breaker.
	member := entityMembership{entity: entity{ID: 1}, id: 1}
	for offset, want := range []int64{3, 1, 2, 4, 6, 5} {
		req := httptest.NewRequest("GET", fmt.Sprintf("/payments?limit=1&offset=%d", offset), nil)
		_, result, err := listPayments(req, tx, member, nil)
		if err != nil {
			t.Fatal(err)
		}
		page := result.([]paymentView)
		if len(page) != 1 || page[0].ID != want {
			t.Fatalf("offset %d: got %+v, want payment %d", offset, page, want)
		}
	}
}
