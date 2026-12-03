package main

import (
	"slices"
	"testing"
)

func TestPostgresReconciliationRecordUUIDUpgrade(t *testing.T) {
	ctx, db := testPostgresDB(t)
	previous := slices.Index(postgresMigrationNames, "069_reconciliation_record_uuids.sql")
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users(id,username,password,active,staff,superuser) VALUES(1,'fixture-review','invalid',TRUE,FALSE,FALSE);
		INSERT INTO entities(id,name,cuit,active) VALUES(1,'Fixture','00000000001',TRUE);
		INSERT INTO outlets(id,entity_id,name,active) VALUES(1,1,'Center',TRUE);
		INSERT INTO reconciliation_read_runs(id,entity_id,state,revision,rules_version,match_reference,created_at)
		    VALUES(1,1,'review',1,1,TRUE,'2026-11-01T12:00:00Z');
		INSERT INTO reconciliation_read_outlets VALUES (1,1);
		INSERT INTO reconciliation_read_sources(id,run_id,side,label,mapping,formats,row_count)
		    VALUES(1,1,'payments','Payment','{}','{}',1),(2,1,'cash_flow','Bank','{}','{}',1);
		INSERT INTO reconciliation_detail_rows(run_id,id,source_id,outlet_id,record_number,payload)
		    VALUES(1,1,1,1,1,'{"id":1,"outlet_id":1,"record_number":1}'),
		          (1,2,2,1,1,'{"id":2,"outlet_id":1,"record_number":1}');
		INSERT INTO reconciliation_detail_groups VALUES (1,1,'{}');
		INSERT INTO reconciliation_detail_members VALUES(1,1,1,1),(1,1,2,2);
		INSERT INTO reconciliation_review_decisions
		    (run_id,group_ordinal,payment_row_id,cash_flow_row_id,acknowledged,operation_key,actor_id)
		    VALUES(1,1,1,2,TRUE,'fixture-pair',1)`); err != nil {
		t.Fatal(err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	var count int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM reconciliation_review_decisions d
		JOIN reconciliation_read_runs r ON r.record_id=d.run_record_id
		JOIN reconciliation_detail_members g ON g.run_record_id=r.record_id AND g.group_ordinal=d.group_ordinal
		JOIN reconciliation_detail_rows row ON row.run_record_id=g.run_record_id AND row.record_id=g.row_record_id
		JOIN reconciliation_read_sources s ON s.run_record_id=row.run_record_id AND s.record_id=row.source_record_id
		WHERE d.operation_key='fixture-pair' AND (row.record_id,s.side) IN
		  ((d.payment_row_record_id,'payments'),(d.cash_flow_row_record_id,'cash_flow'))`).Scan(&count)
	if err != nil || count != 2 {
		t.Fatal("legacy decision lost its two source rows", count, err)
	}
}
