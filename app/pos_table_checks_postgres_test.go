package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type posTableReadTracer func(string)

func (trace posTableReadTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	trace(data.SQL)
	return ctx
}

func (posTableReadTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestPostgresSavedPOSTableCheck(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:slices.Index(postgresMigrationNames, "035_pos_table_check_retirement.sql")]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO users(id,username,password,active,staff,superuser) VALUES
 (51,'qa-cashier','not-logged-in',TRUE,FALSE,FALSE);
INSERT INTO entities(id,name,cuit,active) VALUES (51,'QA A','00000000001',TRUE),(52,'QA B','00000000002',TRUE);
INSERT INTO outlets(id,entity_id,name,active) VALUES (51,51,'QA A1',TRUE),(52,51,'QA A2',TRUE),(53,52,'QA B1',TRUE);
INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES (51,51,51,'administration',TRUE);
INSERT INTO outlet_grants VALUES (51,51);
INSERT INTO pos_products(id,outlet_id,current_revision) VALUES (51,51,1),(53,53,1);
INSERT INTO pos_product_versions(product_id,outlet_id,revision,name,price_minor,active) VALUES
 (51,51,1,'Pan reservado',1250,TRUE),(53,53,1,'Privado de otra entidad',900,TRUE);
WITH prior AS (
 INSERT INTO pos_table_checks(outlet_id,table_number,actor_id,request_id,request_fingerprint,total_minor)
 VALUES (51,8,51,'00112233-4455-4677-8899-aabbccdde000',decode(repeat('00',32),'hex'),1250)
 RETURNING id,outlet_id)
INSERT INTO pos_table_check_items(check_id,outlet_id,product_id,revision,quantity)
 SELECT id,outlet_id,51,1,1 FROM prior;`); err != nil {
		t.Fatal(err)
	}

	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	var backfilled int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pos_table_check_slots s JOIN pos_table_checks c
 ON c.record_id=s.check_record_id AND c.outlet_id=s.outlet_id AND c.table_number=s.table_number
 JOIN pos_table_check_items i ON i.check_record_id=c.record_id JOIN pos_products p ON p.record_id=i.product_record_id
 WHERE s.outlet_id=51 AND s.table_number=8 AND i.quantity=1 AND c.total_minor=1250
 AND p.id=51 AND p.record_id=gomar.legacy_record_uuid('pos_products',51)`).Scan(&backfilled); err != nil || backfilled != 1 {
		t.Fatalf("upgrade lost the existing open check: count=%d err=%v", backfilled, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO pos_product_versions(product_id,outlet_id,revision,name,price_minor,active,product_record_id)
		SELECT 51,51,2,'Wrong UUID',1250,TRUE,record_id FROM pos_products WHERE id=53`); reservationConstraintCode(err) != "23503" {
		t.Fatal("a version accepted another branch's product UUID", err)
	}
	a := app{db: db, enablePOS: true, enablePOSTableChecks: true}
	const body = `{"id_solicitud":"00112233-4455-4677-8899-aabbccddeeff","actor_id":51,"mesa":7,"items":[{"producto_id":51,"revision":1,"cantidad":2}]}`
	m := entityMembership{entity: entity{ID: 51}, id: 51, userID: 51, role: "administration"}
	type answer struct {
		status int
		value  any
		err    error
	}
	call := func(outlet string, actor entityMembership, input string, read bool) answer {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return answer{err: err}
		}
		defer tx.Rollback()
		method, path := "POST", "/local-synthetic"
		if read {
			method, path = "GET", path+input
		}
		r := httptest.NewRequestWithContext(ctx, method, path, nil)
		r.SetPathValue("outlet", outlet)
		r.SetPathValue("table", "7")
		var response answer
		if read {
			response.status, response.value, response.err = a.readPOSTableCheck(r, tx, actor, nil)
		} else {
			response.status, response.value, response.err = lockPOSWriteScope("read_business_data", true, a.savePOSTableCheck)(r, tx, actor, []byte(input))
		}
		if response.err == nil {
			response.err = tx.Commit()
		}
		return response
	}
	expectErr := func(got answer, wanted problem) {
		t.Helper()
		if got.err != wanted || got.value != nil {
			t.Fatalf("failure = %v want %v", got.err, wanted)
		}
	}
	reader := m
	reader.role = "read_only"
	expectErr(call("51", reader, body, false), forbiddenRole)
	expectErr(call("51", m, strings.Replace(body, `"actor_id":51`, `"actor_id":52`, 1), false),
		problem{403, "La cuenta de mesa está asociada a otra sesión de usuario."})
	expectErr(call("51", m, strings.Replace(body, `"actor_id":51`, `"actor_id":null`, 1), false), badInput)
	expectErr(call("52", m, "", true), missingOutlet)
	expectErr(call("51", m, strings.NewReplacer(`"actor_id":51,`, "", `"producto_id":51`, `"producto_id":53`).Replace(body), false), posChangedCatalog)
	expectRefused := func(got answer, id string, table int64, reason string) {
		t.Helper()
		value, ok := got.value.(posTableSaveRejection)
		if got.err != nil || got.status != 409 || !ok || value.RequestID != id || value.Table != table || value.Reason != reason {
			t.Fatalf("rejection %+v, wanted %q for %s at %d", got, reason, id, table)
		}
	}
	const staleID = "00112233-4455-4677-8899-aabbccddee03"
	stale := strings.NewReplacer("00112233-4455-4677-8899-aabbccddeeff", staleID, `"mesa":7`, `"mesa":14`, `"revision":1`, `"revision":2`).Replace(body)
	expectRefused(call("51", m, stale, false), staleID, 14, tableSaveCatalog)
	unseen := strings.Replace(stale, "aabbccddee03", "aabbccddee05", 1)
	changeScope := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	// The caller's pre-transaction membership is stale. Neither an exact
	// existing refusal nor a new refusal is exposed or written once scope
	// changes. The immutable rejection row count below also covers unseen.
	changeScope("UPDATE memberships SET role='read_only' WHERE id=51")
	expectErr(call("51", m, stale, false), forbiddenRole)
	expectErr(call("51", m, unseen, false), forbiddenRole)
	changeScope("UPDATE memberships SET role='administration' WHERE id=51")
	changeScope("UPDATE entities SET active=FALSE WHERE id=51")
	expectErr(call("51", m, stale, false), missingEntity)
	expectErr(call("51", m, unseen, false), missingEntity)
	changeScope("UPDATE entities SET active=TRUE WHERE id=51")
	changeScope("DELETE FROM outlet_grants WHERE membership_id=51 AND outlet_id=51")
	expectErr(call("51", m, stale, false), missingOutlet)
	expectErr(call("51", m, unseen, false), missingOutlet)
	changeScope("INSERT INTO outlet_grants VALUES (51,51)")
	expectRefused(call("51", m, stale, false), staleID, 14, tableSaveCatalog)

	blocker, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback()
	if err = lockPostgresOutlet(ctx, blocker, 51); err != nil {
		t.Fatal(err)
	}
	responses := make(chan answer, 2)
	for range 2 {
		go func() { responses <- call("51", m, body, false) }()
	}
	deadline := time.Now().Add(5 * time.Second)
	for db.Stats().InUse < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if db.Stats().InUse < 3 {
		t.Fatal("expected two concurrent attempts behind the outlet lock")
	}
	if err = blocker.Commit(); err != nil {
		t.Fatal(err)
	}
	results := make([]answer, 0, 2)
	for range 2 {
		select {
		case answer := <-responses:
			results = append(results, answer)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	sort.Slice(results, func(i, j int) bool { return results[i].status < results[j].status })
	r0, r1 := results[0], results[1]
	if r0.err != nil || r1.err != nil || r0.status != 200 || r1.status != 201 || !reflect.DeepEqual(r0.value, r1.value) {
		t.Fatalf("not an exact idempotent replay: %+v %+v", r0, r1)
	}
	legacy := call("51", m, strings.Replace(body, `"actor_id":51,`, "", 1), false)
	if legacy.err != nil || legacy.status != 200 || !reflect.DeepEqual(legacy.value, r0.value) {
		t.Fatalf("older cached shell could not replay: %+v", legacy)
	}
	check, ok := r0.value.(posTableCheck)
	if !ok || check.RequestID != "00112233-4455-4677-8899-aabbccddeeff" || check.Total != 2500 || len(check.Items) != 1 {
		t.Fatalf("invalid check: %+v", check)
	}
	expectErr(call("51", m, strings.Replace(body, `"cantidad":2`, `"cantidad":3`, 1), false), posConflict)
	const occupiedID = "00112233-4455-4677-8899-aabbccddee00"
	occupied := strings.Replace(body, "00112233-4455-4677-8899-aabbccddeeff", occupiedID, 1)
	expectRefused(call("51", m, occupied, false), occupiedID, 7, tableSaveOccupied)
	expectErr(call("51", m, strings.Replace(occupied, `"cantidad":2`, `"cantidad":3`, 1), false), posConflict)
	if _, err = db.ExecContext(ctx, `
INSERT INTO pos_product_versions(product_id,outlet_id,revision,name,price_minor,active) VALUES (51,51,2,'Pan nuevo',1850,TRUE);
UPDATE pos_products SET current_revision=2 WHERE id=51 AND outlet_id=51;`); err != nil {
		t.Fatal(err)
	}
	// Exact delayed requests cannot change outcome when their blocking
	// catalog/slot condition disappears. GET never exposes the request UUID.
	expectRefused(call("51", m, stale, false), staleID, 14, tableSaveCatalog)
	expectRefused(call("51", m, strings.Replace(stale, `"actor_id":51,`, "", 1), false), staleID, 14, tableSaveCatalog)
	reopened := call("51", m, "", true)
	readCheck := check
	readCheck.RequestID = ""
	if reopened.err != nil || !reflect.DeepEqual(reopened.value, readCheck) {
		t.Fatalf("reopening changed the quote: %+v", reopened)
	}
	slotRef := func(table int) string {
		t.Helper()
		var ref string
		if err := db.QueryRowContext(ctx, `SELECT check_record_id::text FROM pos_table_check_slots
			WHERE outlet_id=51 AND table_number=$1`, table).Scan(&ref); err != nil {
			t.Fatal(err)
		}
		return ref
	}
	pinned := "?check=" + slotRef(7)
	if got := call("51", m, pinned, true); got.err != nil || got.status != 200 || !reflect.DeepEqual(got.value, readCheck) {
		t.Fatalf("pinned lookup changed the quote: %+v", got)
	}
	expectErr(call("51", m, "?check="+slotRef(8), true), posLinkedCheckGone)
	expectErr(call("51", reader, pinned, true), forbiddenRole)
	expectErr(call("52", m, pinned, true), missingOutlet)
	for _, query := range []string{
		"?check=", "?check=" + check.ID, "?check=00112233-4455-4677-8899-AABBCCDDEEFF",
		pinned + "&check=" + slotRef(8), pinned + "&other=1",
	} {
		expectErr(call("51", m, query, true), badInput)
	}
	if prior := call("51", m, body, false); prior.err != nil || !reflect.DeepEqual(prior.value, r0.value) {
		t.Fatalf("replay repriced: %+v", prior)
	}
	retire := func(outlet string, actor entityMembership, id, reason string) answer {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return answer{err: err}
		}
		defer tx.Rollback()
		r := httptest.NewRequestWithContext(ctx, "POST", "/local-synthetic", nil)
		r.SetPathValue("outlet", outlet)
		r.SetPathValue("table", "7")
		input := fmt.Sprintf(`{"id_cuenta":%q,"motivo":%q}`, id, reason)
		status, value, err := lockPOSWriteScope("read_business_data", true, a.retirePOSTableCheck)(r, tx, actor, []byte(input))
		if err == nil {
			err = tx.Commit()
		}
		return answer{status, value, err}
	}
	expectErr(retire("51", reader, check.ID, "cancelled"), forbiddenRole)
	expectErr(retire("52", m, check.ID, "cancelled"), missingOutlet)
	expectErr(retire("51", m, check.ID, "paid"), badInput)
	expectErr(retire("51", m, "0"+check.ID, "cancelled"), badInput)
	// At READ COMMITTED the receipt statement can see a closure committed
	// after the slot statement selected the original check.
	cfg, err := postgresConfig(os.Getenv("GOMAR_LOCAL_POSTGRES_TEST_DSN"))
	if err != nil {
		t.Fatal("could not configure the synthetic read connection")
	}
	var first answer
	var selectedSlot, loadedReceipt bool
	cfg.Tracer = posTableReadTracer(func(query string) {
		if strings.Contains(query, "SELECT check_id FROM pos_table_check_slots") {
			selectedSlot = true
		}
		if strings.Contains(query, "FROM pos_table_checks c LEFT JOIN pos_table_check_retirements") {
			if !selectedSlot || loadedReceipt {
				t.Fatal("receipt load did not follow the slot lookup")
			}
			loadedReceipt = true
			first = retire("51", m, check.ID, "cancelled")
		}
	})
	readDB := stdlib.OpenDB(*cfg)
	defer readDB.Close()
	readTx, err := readDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer readTx.Rollback()
	r := httptest.NewRequestWithContext(ctx, "GET", "/local-synthetic"+pinned, nil)
	r.SetPathValue("outlet", "51")
	r.SetPathValue("table", "7")
	status, value, err := a.readPOSTableCheck(r, readTx, m, nil)
	if !loadedReceipt {
		t.Fatal("did not test a closure between the slot and receipt statements")
	}
	if first.err != nil || first.status != 200 || first.value.(posTableCheck).State != "retirada" {
		t.Fatalf("retirement: %+v", first)
	}
	expectErr(answer{status, value, err}, posLinkedCheckGone)
	if err := readTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	expectErr(call("51", m, "", true), posTableCheckMissing)
	expectErr(call("51", m, pinned, true), posLinkedCheckGone)
	expectRefused(call("51", m, occupied, false), occupiedID, 7, tableSaveOccupied)
	replacement := strings.Replace(strings.Replace(body, "aabbccddeeff", "aabbccddee04", 1), `"revision":1`, `"revision":2`, 1)
	next := call("51", m, replacement, false)
	if next.err != nil || next.status != 201 || next.value.(posTableCheck).ID == check.ID {
		t.Fatalf("replacement: %+v", next)
	}
	if retry := retire("51", m, check.ID, "cancelled"); retry.err != nil || !reflect.DeepEqual(first.value, retry.value) {
		t.Fatalf("retire replay incorrectly affected new check: %+v", retry)
	}
	expectErr(retire("51", m, check.ID, "saved_in_error"), posTableCheckChanged)
	retired := first.value.(posTableCheck)
	retired.RequestID = check.RequestID
	if got := call("51", m, body, false); got.err != nil || !reflect.DeepEqual(retired, got.value) {
		t.Fatalf("old save retry returned wrong check: %+v", got)
	}
	replaced := next.value.(posTableCheck)
	replaced.RequestID = ""
	expectErr(call("51", m, pinned, true), posLinkedCheckGone)
	newPinned := "?check=" + slotRef(7)
	if newPinned == pinned {
		t.Fatal("table reuse kept the old check reference")
	}
	if got := call("51", m, newPinned, true); got.err != nil || got.status != 200 || !reflect.DeepEqual(got.value, replaced) {
		t.Fatalf("replacement handoff returned the wrong check: %+v", got)
	}
	if got := call("51", m, "", true); got.err != nil || !reflect.DeepEqual(replaced, got.value) {
		t.Fatalf("replacement lost or repriced: %+v", got)
	}
	if _, err := db.ExecContext(ctx, `UPDATE pos_table_check_retirements SET reason='saved_in_error'`); err == nil {
		t.Fatal("retirement record was mutable")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM pos_table_check_save_rejections`); err == nil {
		t.Fatal("rejection record was mutable")
	}
	for table, want := range map[string]int{"pos_table_checks": 3, "pos_table_check_items": 3, "pos_table_check_slots": 2, "pos_table_check_retirements": 1, "pos_table_check_save_rejections": 2, "pos_sales": 0, "stock_movements": 0, "ap_payments": 0, "reservation_requests": 0} {
		var count int
		if err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %s", table)).Scan(&count); err != nil || count != want {
			t.Fatalf("%s count=%d want=%d err=%v", table, count, want, err)
		}
	}
}
