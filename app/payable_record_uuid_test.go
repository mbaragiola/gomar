package main

import (
	"slices"
	"testing"
)

func TestPostgresPayableRecordUUIDUpgrade(t *testing.T) {
	ctx, db := testPostgresDB(t)
	previous := slices.Index(postgresMigrationNames, "068_payable_record_uuids.sql")
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users(id,username,password,active,staff,superuser) VALUES(1,'fixture-ledger','invalid',TRUE,FALSE,FALSE);
		INSERT INTO entities(id,name,cuit,active) VALUES(1,'Fixture','00000000001',TRUE);
		INSERT INTO outlets(id,entity_id,name,active) VALUES(1,1,'Center',TRUE);
		INSERT INTO suppliers(id,entity_id,name,cuit,active) VALUES(1,1,'Supplier','00000000002',TRUE);
		INSERT INTO documents(id,entity_id,outlet_id,supplier_id,issuer_cuit,document_type,letter,point_of_sale,number,
			issue_date,currency,total_minor,description,status,revision,created_at,updated_at)
		VALUES(1,1,1,1,'00000000002','invoice','A',2,10,'2026-11-01','ARS',500,'','reviewed',1,'2026-11-01','2026-11-01');
		INSERT INTO ap_payables(id,entity_id,outlet_id,supplier_id,source_document_id,currency,original_minor,balance_minor,
			supplier_name_snapshot,supplier_cuit_snapshot,document_reference_snapshot,issue_date_snapshot,posted_by_id,posted_at)
		VALUES (1,1,1,1,1,'ARS',500,500,'Supplier','00000000002','A 0002-00000010','2026-11-01',1,'2026-11-01');
		INSERT INTO ap_payments(id,entity_id,outlet_id,supplier_id,currency,total_minor,method,reference,status,kind,
			reversal_of_id,reversal_reason,created_by_id,created_at,posted_by_id,posted_at,post_key)
		VALUES (1,1,1,1,'ARS',300,'cash','','reversed','payment',NULL,'',1,'2026-11-03',1,'2026-11-03','test-first'),
		       (2,1,1,1,'ARS',300,'cash','','posted','reversal',1,'Fixture correction',1,'2026-11-04',1,'2026-11-04','test-second');
		INSERT INTO ap_allocations(id,payment_id,payable_id,amount_minor,reverses_id,created_at)
		VALUES(1,1,1,300,NULL,'2026-11-03'),(2,2,1,300,1,'2026-11-04');
		INSERT INTO ap_ledger(payable_id,payment_id,kind,delta_minor,balance_minor,actor_id,reason,occurred_at)
		VALUES (1,1,'payment',-300,200,1,'fixture payment','2026-11-03'),
		       (1,2,'reversal',300,500,1,'fixture reversal','2026-11-04');`); err != nil {
		t.Fatal(err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	var valid bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM ap_allocations x JOIN ap_allocations prior ON prior.record_id=x.reverses_record_id
		JOIN ap_payments reversal ON reversal.record_id=x.payment_record_id
		JOIN ap_payments paid ON paid.record_id=reversal.reversal_of_record_id AND paid.record_id=prior.payment_record_id
		JOIN ap_payables invoice ON invoice.record_id=x.payable_record_id AND invoice.record_id=prior.payable_record_id
		JOIN ap_ledger ledger ON ledger.payment_record_id=reversal.record_id AND ledger.payable_record_id=invoice.record_id
		WHERE x.id=2 AND x.amount_minor=300 AND invoice.balance_minor=500 AND ledger.delta_minor=300
		  AND ledger.balance_minor=500 AND paid.post_key='test-first' AND reversal.reversal_reason='Fixture correction')`).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("legacy reversal lost its payment, amount, allocation or ledger entry", err)
	}
}
