package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

type reconciliationQueryCount struct{ reads int }

func (c *reconciliationQueryCount) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "reconciliation_detail_") || strings.Contains(data.SQL, "reconciliation_review_decisions") {
		c.reads++
	}
	return ctx
}
func (*reconciliationQueryCount) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestPostgresReconciliationBulkImportAndPrepare(t *testing.T) {
	ctx, db := testPostgresDB(t)
	var hasSchema bool
	if err := db.QueryRowContext(ctx, "SELECT to_regnamespace('gomar') IS NOT NULL").Scan(&hasSchema); err != nil || hasSchema {
		t.Fatalf("requires an empty QA database: schema present=%t: %v", hasSchema, err)
	}
	previous := slices.Index(postgresMigrationNames, "078_reconciliation_statement_highwater.sql")
	if previous <= 0 {
		t.Fatal("missing 078_reconciliation_statement_highwater.sql migration")
	}
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	// Verify pre-078 trigger was row-level, then apply 078 and verify statement-level transition trigger.
	var beforeRowLevel bool
	if err := db.QueryRowContext(ctx, `SELECT (tgtype & 1) <> 0 FROM pg_trigger
		WHERE tgname='reconciliation_row_highwater_after_insert' AND NOT tgisinternal`).Scan(&beforeRowLevel); err != nil || !beforeRowLevel {
		t.Fatalf("expected row-level trigger before migration 078: rowLevel=%t err=%v", beforeRowLevel, err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := verifyPostgresMigrations(ctx, db); err != nil {
		t.Fatal(err)
	}
	var afterRowLevel bool
	var newTable string
	if err := db.QueryRowContext(ctx, `SELECT (tgtype & 1) <> 0, COALESCE(tgnewtable, '') FROM pg_trigger
		WHERE tgname='reconciliation_row_highwater_after_insert' AND NOT tgisinternal`).Scan(&afterRowLevel, &newTable); err != nil {
		t.Fatal(err)
	}
	if afterRowLevel || newTable != "inserted" {
		t.Fatalf("expected statement-level transition trigger after migration 078: rowLevel=%t newTable=%q", afterRowLevel, newTable)
	}

	const password = "bulk-reconciliation-fixture"
	for _, cmd := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users(id,username,password,active,staff,superuser) VALUES (1,'bulk-operator',$1,true,false,false)`, []any{encodePassword(password)}},
		{`INSERT INTO entities(id,name,cuit,active) VALUES (1,'Comercio Bulk','20111111112',true)`, nil},
		{`INSERT INTO outlets(id,entity_id,name,active) VALUES (1,1,'Sucursal Centro',true)`, nil},
		{`INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES (1,1,1,'administration',true)`, nil},
		{`INSERT INTO outlet_grants(membership_id,outlet_id) VALUES (1,1)`, nil},
	} {
		if _, err := db.ExecContext(ctx, cmd.sql, cmd.args...); err != nil {
			t.Fatal(err)
		}
	}

	handler := (&app{db: db, host: "example.com"}).routes()
	cookies := postgresTestCookies(t, handler, "bulk-operator", password)
	invoke := func(req *http.Request) *httptest.ResponseRecorder {
		for _, c := range cookies {
			req.AddCookie(c)
			if c.Name == "csrftoken" {
				req.Header.Set("X-CSRFToken", c.Value)
			}
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/entities/1/reconciliations",
		strings.NewReader(`{"outlet_ids":[1],"match_reference":true}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := invoke(createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create run: %d %s", createRec.Code, createRec.Body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	decodeReconciliationFixture(t, createRec.Body.Bytes(), &created)

	const rowsPerSide = 2500
	buildUpload := func(side string, expectedRevision int, opKey string) *http.Request {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for name, value := range map[string]string{
			"mapping":           `{"date":0,"amount":1,"reference":2,"category":3}`,
			"date_format":       "%Y-%m-%d",
			"default_currency":  "ARS",
			"default_outlet_id": "1",
			"side":              side,
			"expected_revision": fmt.Sprint(expectedRevision),
			"operation_key":     opKey,
		} {
			if err := form.WriteField(name, value); err != nil {
				t.Fatal(err)
			}
		}
		file, err := form.CreateFormFile("file", side+".csv")
		if err != nil {
			t.Fatal(err)
		}
		var csvBuf bytes.Buffer
		csvBuf.WriteString("fecha,importe,referencia,categoria\n")
		for i := 1; i <= rowsPerSide; i++ {
			fmt.Fprintf(&csvBuf, "2026-11-01,%d.00,REF-%05d,ventas\n", i, i)
		}
		if _, err := file.Write(csvBuf.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/entities/1/reconciliations/%d/sources", created.ID), &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		return req
	}

	if _, err := db.ExecContext(ctx, `SELECT pg_stat_reset()`); err != nil {
		t.Logf("pg_stat_reset skipped: %v", err)
	}
	start := time.Now()
	payRec := invoke(buildUpload("payments", 1, "bulk-payments-1"))
	if payRec.Code != http.StatusCreated {
		t.Fatalf("import payments: %d %s", payRec.Code, payRec.Body)
	}
	cashRec := invoke(buildUpload("cash_flow", 2, "bulk-cash-1"))
	if cashRec.Code != http.StatusCreated {
		t.Fatalf("import cash_flow: %d %s", cashRec.Code, cashRec.Body)
	}
	importElapsed := time.Since(start)

	// Verify idempotent replay still matches every row payload.
	replayRec := invoke(buildUpload("payments", 1, "bulk-payments-1"))
	if replayRec.Code != http.StatusCreated {
		t.Fatalf("replay payments: %d %s", replayRec.Code, replayRec.Body)
	}
	var replayBody struct {
		Replayed bool `json:"replayed"`
	}
	if err := json.Unmarshal(replayRec.Body.Bytes(), &replayBody); err != nil || !replayBody.Replayed {
		t.Fatalf("expected replayed=true, got %s (err=%v)", replayRec.Body, err)
	}

	var rowCount, minID, maxID, distinctUUIDs, hwSource, hwRow int64
	if err := db.QueryRowContext(ctx, `SELECT count(*), min(id), max(id), count(DISTINCT record_id)
		FROM reconciliation_detail_rows WHERE run_id=$1`, created.ID).
		Scan(&rowCount, &minID, &maxID, &distinctUUIDs); err != nil {
		t.Fatal(err)
	}
	if rowCount != rowsPerSide*2 || minID != 1 || maxID != rowsPerSide*2 || distinctUUIDs != rowsPerSide*2 {
		t.Fatalf("rows mismatch: count=%d min=%d max=%d distinctUUIDs=%d", rowCount, minID, maxID, distinctUUIDs)
	}
	if err := db.QueryRowContext(ctx, `SELECT source_id, row_id FROM reconciliation_source_highwater WHERE singleton=1`).
		Scan(&hwSource, &hwRow); err != nil {
		t.Fatal(err)
	}
	if hwSource != 2 || hwRow != rowsPerSide*2 {
		t.Fatalf("highwater mismatch: source_id=%d row_id=%d", hwSource, hwRow)
	}

	// Prepare groups and members via chunked unnest inserts.
	prepStart := time.Now()
	prepReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/entities/1/reconciliations/%d/prepare", created.ID),
		strings.NewReader(`{"expected_revision":3,"operation_key":"bulk-prepare-1"}`))
	prepReq.Header.Set("Content-Type", "application/json")
	prepRec := invoke(prepReq)
	if prepRec.Code != http.StatusOK {
		t.Fatalf("prepare run: %d %s", prepRec.Code, prepRec.Body)
	}
	prepareElapsed := time.Since(prepStart)

	var groupCount, minGroupOrd, maxGroupOrd, memberCount int64
	if err := db.QueryRowContext(ctx, `SELECT count(*), min(ordinal), max(ordinal)
		FROM reconciliation_detail_groups WHERE run_id=$1`, created.ID).
		Scan(&groupCount, &minGroupOrd, &maxGroupOrd); err != nil {
		t.Fatal(err)
	}
	if groupCount != rowsPerSide || minGroupOrd != 1 || maxGroupOrd != rowsPerSide {
		t.Fatalf("groups mismatch: count=%d min=%d max=%d", groupCount, minGroupOrd, maxGroupOrd)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM reconciliation_detail_members WHERE run_id=$1`, created.ID).
		Scan(&memberCount); err != nil {
		t.Fatal(err)
	}
	if memberCount != rowsPerSide*2 {
		t.Fatalf("members mismatch: got %d want %d", memberCount, rowsPerSide*2)
	}

	// Verify candidate page endpoint reads the bulk-prepared data accurately.
	cfg, err := postgresConfig(os.Getenv("GOMAR_LOCAL_POSTGRES_TEST_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	counter := &reconciliationQueryCount{}
	cfg.Tracer = counter
	traced := stdlib.OpenDB(*cfg)
	defer traced.Close()
	handler = (&app{db: traced, host: "example.com"}).routes()
	candRec := invoke(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/entities/1/reconciliations/%d/candidates?page=1&page_size=25", created.ID), nil))
	if candRec.Code != http.StatusOK {
		t.Fatalf("candidates page: %d %s", candRec.Code, candRec.Body)
	}
	var candPage struct {
		Total int64                         `json:"total"`
		Items []reconciliationCandidateRead `json:"items"`
	}
	if err := json.Unmarshal(candRec.Body.Bytes(), &candPage); err != nil {
		t.Fatal(err)
	}
	if candPage.Total != rowsPerSide || len(candPage.Items) != 25 || candPage.Items[0].Kind != "candidate" {
		t.Fatalf("unexpected candidates page: total=%d len=%d first=%+v", candPage.Total, len(candPage.Items), candPage.Items)
	}

	t.Logf("25 candidates: %d detail queries", counter.reads)
	if counter.reads != 2 {
		t.Fatalf("expected one count and one page read, got %d", counter.reads)
	}
	for i, item := range candPage.Items {
		if item.ID != int64(i+1) || len(item.Payments) != 1 || len(item.CashFlow) != 1 || item.Decisions == nil {
			t.Fatalf("bad group %d: %+v", i, item)
		}
	}
	counter.reads = 0
	next := invoke(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/entities/1/reconciliations/%d/candidates?page=2&page_size=1&payment_member_page=2&member_page_size=1", created.ID), nil))
	decodeReconciliationFixture(t, next.Body.Bytes(), &candPage)
	if next.Code != 200 || len(candPage.Items) != 1 || counter.reads != 2 {
		t.Fatalf("next page: %d %s (%d reads)", next.Code, next.Body, counter.reads)
	}
	item := candPage.Items[0]
	if item.ID != 2 || item.PaymentCount != 1 || item.Payments == nil || len(item.Payments) != 0 || len(item.CashFlow) != 1 {
		t.Fatalf("independent member pages: %+v", item)
	}

	// Confirm highwater table was updated once per batch statement, not once per row.
	if _, err := db.ExecContext(ctx, `SELECT pg_stat_force_next_flush()`); err != nil {
		t.Fatalf("flush pg_stat stats: %v", err)
	}
	var hwUpdates int64
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(n_tup_upd, 0) FROM pg_stat_user_tables
		WHERE schemaname='gomar' AND relname='reconciliation_source_highwater'`).Scan(&hwUpdates); err != nil {
		t.Fatalf("query highwater update count: %v", err)
	}
	// 2 source inserts + 6 row chunks (3 per 2500-row side) = 8 updates, far below 5000 per-row updates.
	if hwUpdates == 0 || hwUpdates > 20 {
		t.Fatalf("expected batched highwater updates (around 8), got %d updates for %d rows", hwUpdates, rowsPerSide*2)
	}
	t.Logf("bulk 5000-row import=%s prepare=%s highwater_updates=%d", importElapsed, prepareElapsed, hwUpdates)
}
