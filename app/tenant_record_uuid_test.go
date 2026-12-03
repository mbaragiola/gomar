package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestPostgresTenantUUIDForeignKeyUpgrade(t *testing.T) {
	ctx, db := testPostgresDB(t)
	previous := slices.Index(postgresMigrationNames, "072_tenant_uuid_keys.sql")
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users(id,username,password,active,staff,superuser) VALUES (1,'owner','!synthetic',TRUE,FALSE,FALSE),(2,'other','!synthetic',TRUE,FALSE,FALSE);
		INSERT INTO entities(id,name,cuit,active) VALUES(1,'Tenant','00000000001',TRUE),(2,'Other','00000000002',TRUE);
		INSERT INTO outlets(id,entity_id,name,active) VALUES(1,1,'Center',TRUE),(2,2,'Other',TRUE);
		INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES(1,1,1,'administration',TRUE);
		INSERT INTO outlet_grants(membership_id,outlet_id) VALUES(1,1);
		INSERT INTO suppliers(id,entity_id,name,cuit,active) VALUES(1,1,'Supplier','00000000003',TRUE);
		INSERT INTO access_events(entity_id,membership_id,actor_id,action,before,after,occurred_at)
		VALUES(1,1,1,'create_membership','{}','{}','2026-11-15T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	var account, other, entity, outlet, otherEntity string
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT record_id FROM users WHERE id=1),(SELECT record_id FROM users WHERE id=2),
		(SELECT record_id FROM entities WHERE id=1),(SELECT record_id FROM outlets WHERE id=1),
		(SELECT record_id FROM entities WHERE id=2)`).
		Scan(&account, &other, &entity, &outlet, &otherEntity); err != nil ||
		len(account) != 36 || account[14] != '7' {
		t.Fatal("fixture needs previously issued UUIDv7 keys", err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	var mapped bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM access_events a
		JOIN memberships m ON m.record_id=a.membership_record_id
		JOIN outlet_grants g ON g.membership_record_id=m.record_id
		JOIN suppliers s ON s.entity_record_id=a.entity_record_id
		WHERE a.actor_record_id=$1 AND a.entity_record_id=$2 AND g.outlet_record_id=$3 AND s.id=1)`,
		account, entity, outlet).Scan(&mapped); err != nil || !mapped {
		t.Fatal("previous UUIDv7 keys did not survive the tenant backfill", mapped, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO access_events(entity_id,membership_id,actor_id,action,before,after,occurred_at,actor_record_id)
		VALUES(1,1,1,'create_membership','{}','{}','2026-11-15T12:00:00Z',$1)`, other); reservationConstraintCode(err) != "23503" {
		t.Fatal("an audit accepted another account's UUID", err)
	}
	a := &app{db: db, host: "example.com", enableMCP: true}
	router := a.routes()
	cookies := nativeDocumentSession(t, a, router, 1)
	invoke := func(method, path, body, bearer string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://example.com"+path, strings.NewReader(body)).WithContext(ctx)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		} else {
			for _, c := range cookies {
				r.AddCookie(c)
				if c.Name == "csrftoken" {
					r.Header.Set("X-CSRFToken", c.Value)
				}
			}
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	if viaUUID := invoke("GET", "/api/v1/entities/"+entity+"/outlets", "", "", 200); !strings.Contains(viaUUID, outlet) ||
		viaUUID != invoke("GET", "/api/v1/entities/1/outlets", "", "", 200) {
		t.Fatal("legacy and UUID workspace paths resolved differently")
	}
	invoke("GET", "/api/v1/entities/"+otherEntity+"/outlets", "", "", 404)
	var key struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(invoke("POST", "/api/v1/auth/mcp-token", `{"entity_id":1,"outlet_id":1}`, "", 201)), &key); err != nil || key.Token == "" {
		t.Fatal("missing synthetic read token", err)
	}
	if actual := invoke("GET", "/api/v1/mcp/entities/"+entity+"/outlets", "", key.Token, 200); !strings.Contains(actual, outlet) {
		t.Fatal("MCP listing omitted the branch UUID")
	}
	invoke("GET", "/api/v1/mcp/entities/"+otherEntity+"/outlets", "", key.Token, 404)
}

func TestPostgresTenantRecordUUIDUpgrade(t *testing.T) {
	ctx, db := testPostgresDB(t)
	previous := slices.Index(postgresMigrationNames, "058_tenant_record_uuids.sql")
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:previous]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users(id,username,password,active,staff,superuser) VALUES
		    (1,'old-user','invalid',TRUE,FALSE,FALSE),(2,'other-user','invalid',TRUE,FALSE,FALSE);
		INSERT INTO entities(id,name,cuit,active) VALUES (1,'Legacy tenant','00000000001',TRUE);
		INSERT INTO outlets(id,entity_id,name,active) VALUES (1,1,'Legacy branch',TRUE);
		INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES (1,1,1,'administration',TRUE);
		INSERT INTO outlet_grants VALUES (1,1);
		INSERT INTO sessions(token_hash,user_id,password_digest,expires) VALUES ('session',1,'fixture',1);
		INSERT INTO admin_recovery_sessions VALUES (decode(repeat('ab',32),'hex'),1,decode(repeat('bc',32),'hex'),1);
		INSERT INTO provider_identities VALUES ('google','https://accounts.google.com','fixture-subject',1,1)`); err != nil {
		t.Fatal(err)
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	var userID, businessID, branchID, membershipID string
	err := db.QueryRowContext(ctx, `SELECT u.record_id,e.record_id,b.record_id,m.record_id
		FROM users u JOIN memberships m ON m.user_record_id=u.record_id
		JOIN entities e ON e.record_id=m.entity_record_id
		JOIN outlet_grants g ON g.membership_record_id=m.record_id
		JOIN outlets b ON b.record_id=g.outlet_record_id AND b.entity_record_id=e.record_id
		JOIN sessions s ON s.user_record_id=u.record_id AND s.token_hash='session'
		JOIN admin_recovery_sessions r ON r.user_record_id=u.record_id AND r.token_hash=decode(repeat('ab',32),'hex')
		JOIN provider_identities p ON p.user_record_id=u.record_id AND p.subject='fixture-subject'
		WHERE u.id=1 AND e.id=1 AND b.id=1 AND m.id=1`).
		Scan(&userID, &businessID, &branchID, &membershipID)
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, id := range []string{userID, businessID, branchID, membershipID} {
		if len(id) != 36 || id[14] != '8' || seen[id] {
			t.Fatal("legacy key is not a unique namespaced UUIDv8", id)
		}
		seen[id] = true
	}

	var fresh string
	if err := db.QueryRowContext(ctx, `INSERT INTO users(id,username,password,active,staff,superuser)
		VALUES (3,'new-user','invalid',TRUE,FALSE,FALSE) RETURNING record_id`).Scan(&fresh); err != nil ||
		len(fresh) != 36 || fresh[14] != '7' || !slices.Contains([]byte("89ab"), fresh[19]) {
		t.Fatal(fresh, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,password_digest,expires,user_record_id)
		VALUES ('wrong',3,'fixture',1,$1)`, userID); reservationConstraintCode(err) != "23503" {
		t.Fatal("mismatched user keys were accepted", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO outlets(id,entity_id,name,active) VALUES (2,1,'Second branch',TRUE);
		INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES (2,2,1,'read_only',TRUE)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO outlet_grants(membership_id,outlet_id,outlet_record_id)
		VALUES (2,2,$1)`, branchID); reservationConstraintCode(err) != "23503" {
		t.Fatal("mismatched branch keys were accepted", err)
	}
	var sessionUser string
	if err := db.QueryRowContext(ctx, `INSERT INTO sessions(token_hash,user_id,password_digest,expires)
		VALUES ('new-session',3,'fixture',1) RETURNING user_record_id`).Scan(&sessionUser); err != nil || sessionUser != fresh {
		t.Fatal(sessionUser, err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM users WHERE id=1`); !slices.Contains([]string{"23001", "23503"}, reservationConstraintCode(err)) {
		t.Fatal("delete did not reject a referenced user", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM users WHERE record_id=$1`, fresh); err != nil {
		t.Fatal(err)
	}
	var sessionLeft bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE token_hash='new-session')`).Scan(&sessionLeft); err != nil || sessionLeft {
		t.Fatal(sessionLeft, err)
	}
}
