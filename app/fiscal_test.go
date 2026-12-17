package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	fiscal "github.com/mbaragiola/gomar/app/internal/tenantfiscalpreview"
)

func TestFiscalDisabled(t *testing.T) {
	if err := validateFiscalConfig(false, nil); err != nil {
		t.Fatal(err)
	}
	settings := map[string]string{"GOMAR_ARCA_POINT_OF_SALE": "99999", "GOMAR_ARCA_CUIT": "fixture-only", "GOMAR_ARCA_CERT_REF": "fixture-cert", "GOMAR_ARCA_KEY_REF": "fixture-key"}
	get := func(k string) string { return settings[k] }
	for key, value := range settings {
		settings[key] = " "
		if err := validateFiscalConfig(true, get); err == nil || !strings.Contains(err.Error(), "requires") {
			t.Fatalf("missing %s: %v", key, err)
		}
		settings[key] = value
	}
	if err := validateFiscalConfig(true, get); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatal(err)
	}
}

type fakeWSFE struct {
	submits, lookups int
	saved            fiscal.Reply
}

func (f *fakeWSFE) FECAESolicitar(_ context.Context, p fiscal.Payload) fiscal.Reply {
	f.submits++
	f.saved = fiscal.Reply{Outcome: fiscal.Approved, Echo: p, Code: "11111111111111", ExpiresOn: "2026-01-11"}
	return fiscal.Reply{Outcome: fiscal.Unavailable} // lost after authorization
}
func (f *fakeWSFE) FECompConsultar(_ context.Context, k fiscal.Key) fiscal.Reply {
	f.lookups++
	if f.lookups == 1 || k != f.saved.Echo.Key {
		return fiscal.Reply{Outcome: fiscal.NotFound}
	}
	return f.saved
}

func TestPostgresFiscalCheck(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:87]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
 INSERT INTO users(id,username,password,active,staff,superuser) VALUES (85,'fixture-staff','unused',true,false,false);
 INSERT INTO entities(id,name,cuit,active) VALUES (85,'Fixture','00000000001',true);
 INSERT INTO outlets(id,entity_id,name,active) VALUES (85,85,'Fixture outlet',true);
 INSERT INTO pos_table_checks(outlet_id,table_number,actor_id,request_id,request_fingerprint,total_minor)
 VALUES (85,7,85,'00112233-4455-4677-8899-aabbccdde000',decode(repeat('00',32),'hex'),1250)`); err != nil {
		t.Fatal(err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := db.QueryRowContext(ctx, "SELECT id FROM pos_table_checks").Scan(&id); err != nil {
		t.Fatal(err)
	}
	status := func(want string) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		check, err := loadPOSTableCheck(ctx, tx, 85, 7, id)
		if err != nil || check.Fiscal != want {
			t.Fatalf("want %s, got %s: %v", want, check.Fiscal, err)
		}
	}
	scope := fiscal.Scope{EntityID: 85, OutletID: 85}
	history, err := fiscal.NewFollowup(fiscal.FollowupScope{Scope: scope, CheckID: id})
	if err != nil {
		t.Fatal(err)
	}
	history, err = history.Record(fiscal.FollowupEvent{Scope: fiscal.FollowupScope{Scope: scope, CheckID: id}, ID: 1, Kind: fiscal.ServiceCompletedWitness})
	if err != nil {
		t.Fatal(err)
	}
	view, err := history.View(fiscal.FollowupScope{Scope: scope, CheckID: id})
	if err != nil || view.Status != fiscal.ReviewPending {
		t.Fatal(view, err)
	}
	status("pending")
	pilot := fiscal.Pilot{Scope: scope, Enabled: true, Issuer: "fixture-only", PointOfSale: 99999}
	operator := fiscal.Operator{Scope: scope, ActorID: 85, MayIssue: true}
	sale := fiscal.Sale{Scope: scope, ID: id, TotalMinor: 1250, OperationDate: "2026-01-01", OnlineRecorded: true, Due: true}
	preview, err := fiscal.Prepare(pilot, operator, sale)
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := fiscal.Confirm(preview, pilot, operator, sale)
	if err != nil {
		t.Fatal(err)
	}
	ws := new(fakeWSFE)
	issue := func(number int) error {
		attempt, err := confirmed.WithReservedNumber(number)
		if err != nil {
			t.Fatal(err)
		}
		return fiscal.IssueCheck(ctx, db, attempt, fiscal.ARCA{Service: ws})
	}
	for range 2 {
		if err := issue(1); !errors.Is(err, fiscal.ErrUnavailable) {
			t.Fatal(err)
		}
		status("needs_reconciliation")
	}
	if err := issue(2); err == nil {
		t.Fatal("accepted changed number")
	}
	for range 2 {
		if err := issue(1); err != nil {
			t.Fatal(err)
		}
		status("issued")
	}
	if ws.submits != 1 || ws.lookups != 2 {
		t.Fatal(ws)
	}
}
