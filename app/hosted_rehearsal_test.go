package main

import (
	"testing"
	"time"
)

func TestPostgresHostedUpgrade(t *testing.T) {
	ctx, db := testPostgresDB(t)
	const previous = 78
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO gomar.whatsapp_events(event_key,sent_at)
 SELECT sha256(convert_to(i::text,'UTF8')),i FROM generate_series(1,10000) AS i`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM gomar.whatsapp_events WHERE state='completed' AND claim_token='' AND lease_until=0
 AND event_key=sha256(convert_to(sent_at::text,'UTF8'))`).Scan(&count); err != nil || count != 10000 {
		t.Fatal(count, err)
	}
	t.Logf("schema %d to %d with %d events took %s", previous, len(postgresMigrationNames), count, elapsed)
	if elapsed >= 30*time.Second {
		t.Fatal("upgrade exceeded startup budget")
	}
}
