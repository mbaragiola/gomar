package main

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func seedAIBudget(t *testing.T, b *whatsappBot) {
	t.Helper()
	b.cfg.AIInputNanos = 1000
	b.cfg.AIOutputNanos = 1000
	b.cfg.AIRatesUntil = "2099-01-01T00:00:00Z"
	if _, err := b.db.Exec(`INSERT INTO users(id,username,password,active,staff,superuser) VALUES(99,'budget-admin','unused',true,false,false);
 INSERT INTO whatsapp_ai_budget SELECT o.record_id,100,1,u.record_id FROM outlets o,users u WHERE u.id=99`); err != nil {
		t.Fatal(err)
	}
}

func TestAIPrices(t *testing.T) {
	now := time.Now()
	p := aiPrices{1, 1, now, true}
	if p.reserve(now) != 0 {
		t.Fatal("expired rates")
	}
	p.until = now.Add(time.Hour)
	p.enabled = false
	if p.reserve(now) != 0 {
		t.Fatal("missing key")
	}
	p.enabled = true
	p.input = 0
	if p.reserve(now) != 0 {
		t.Fatal("unknown input rate")
	}
}

func TestPostgresAIBudget(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	b := &whatsappBot{db: db, openAIKey: "fixture"}
	seedAIBudget(t, b)
	if _, err := db.Exec("UPDATE whatsapp_ai_budget SET cents=1"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 3, 1, 2, 59, 59, 0, time.UTC)
	b.now = func() time.Time { return now }
	turn := aiTurn{1, "first", []byte("chat"), now}
	if !b.reserveCall(ctx, turn) || b.reserveCall(ctx, turn) {
		t.Fatal("retry")
	}
	results := make(chan bool, 2)
	for _, event := range []string{"a", "b"} {
		next := turn
		next.event = event
		go func() { results <- b.reserveCall(ctx, next) }()
	}
	if <-results == <-results {
		t.Fatal("last hold")
	}
	s, err := budgetSummary(ctx, db, 1, b.pricing(), now)
	if err != nil || !s.Exhausted || s.Pending != 2 || s.Reset != now.Unix()+1 {
		t.Fatal(s, err)
	}
	restarted := &whatsappBot{db: db, cfg: b.cfg, openAIKey: b.openAIKey, now: b.now}
	if restarted.reconcile(ctx, turn, 0, 0) || !restarted.reconcile(ctx, turn, 100, 20) || restarted.reconcile(ctx, turn, 100, 20) {
		t.Fatal("usage")
	}
	s, err = budgetSummary(ctx, db, 1, b.pricing(), now)
	if err != nil || s.Nanos != 4280000 || s.Pending != 1 {
		t.Fatal(s, err)
	}
	turn.outlet = 2
	turn.event = "other"
	if !restarted.reserveCall(ctx, turn) {
		t.Fatal("other branch")
	}
	turn.outlet = 1
	turn.now = now.Add(time.Second)
	b.now = func() time.Time { return turn.now }
	for i := 0; i < 12; i++ {
		turn.event = fmt.Sprint(i)
		if !b.reserveCall(ctx, turn) || !b.reconcile(ctx, turn, 1, 1) {
			t.Fatal(i)
		}
	}
	turn.event = "extra"
	if b.reserveCall(ctx, turn) {
		t.Fatal("chat cap")
	}
	delayed := aiTurn{3, "delayed", turn.chat, now}
	fresh := delayed
	fresh.now = turn.now
	for _, event := range []string{"current-a", "current-b"} {
		fresh.event = event
		if !b.reserveCall(ctx, fresh) {
			t.Fatal(event)
		}
	}
	if b.reserveCall(ctx, delayed) {
		t.Fatal("late turn used previous month")
	}
	b.cfg.AIRatesUntil = turn.now.Format(time.RFC3339)
	delayed.outlet = 4
	delayed.event = "expired"
	if b.reserveCall(ctx, delayed) {
		t.Fatal("late turn used expired rates")
	}
}

func TestPostgresAIBudgetPermissions(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedPublishedReservationScope(t, ctx, db)
	if _, err := db.Exec(`INSERT INTO users(id,username,password,active,staff,superuser) VALUES(1,'admin','unused',true,false,false);
 INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES(1,1,1,'administration',true);
 INSERT INTO outlet_grants VALUES(1,1)`); err != nil {
		t.Fatal(err)
	}
	a := &app{}
	change := func(outlet, role string, approve bool) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		m, err := scopedMembership(tx, 1, 1, "")
		if err != nil {
			t.Fatal(err)
		}
		m.role = role
		r := httptest.NewRequest("PUT", "/", nil).WithContext(ctx)
		r.SetPathValue("outlet", outlet)
		_, _, err = a.aiBudget(r, tx, m, []byte(fmt.Sprintf(`{"approve":%t,"cents":500,"revision":0}`, approve)))
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if change("1", "staff", true) == nil || change("2", "administration", true) == nil || change("3", "administration", true) == nil || change("1", "administration", false) == nil {
		t.Fatal("missing approval or scope")
	}
	if err := change("1", "administration", true); err != nil {
		t.Fatal(err)
	}
	if change("1", "administration", true) == nil {
		t.Fatal("stale edit")
	}
}
