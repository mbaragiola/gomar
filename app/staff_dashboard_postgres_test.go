package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestPostgresStaffDashboardDiscoverSellingScope(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	const password = "synthetic-staff-fixture-password"
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id,username,password,active,staff,superuser)
	VALUES(1,'fixture-account',$1,TRUE,FALSE,FALSE)`, encodePassword(password)); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO entities(id,name,cuit,active) VALUES(1,'Comercio Uno','00000000001',TRUE),
		   (2,'Solo consulta','00000000002',TRUE),(3,'Entidad ajena','00000000003',TRUE),(4,'Comercio Tres','00000000004',TRUE),
		   (5,'Comercio Cuatro','00000000005',TRUE)`,
		`INSERT INTO outlets(id,entity_id,name,active) VALUES(10,1,'Centro',TRUE),(11,1,'Privado',TRUE),(20,2,'Consulta',TRUE),
		   (30,3,'Ajeno',TRUE),(40,4,'Compras',TRUE),(50,5,'Contabilidad',TRUE),(12,1,'Desactivado',FALSE)`,
		`INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES(1,1,1,'administration',TRUE),(2,1,2,'read_only',TRUE),
		   (4,1,4,'purchasing',TRUE),(5,1,5,'accounting',TRUE)`,
		`INSERT INTO outlet_grants(membership_id,outlet_id) VALUES(1,10),(1,12),(2,20),(4,40),(5,50)`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	without := (&app{db: db, host: "example.com"}).routes()
	with := (&app{db: db, host: "example.com", enablePOS: true}).routes()
	jar := postgresTestCookies(t, without, "fixture-account", password)
	get := func(h http.Handler, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, "GET", "http://example.com"+path, nil)
		for _, c := range jar {
			r.AddCookie(c)
		}
		out := httptest.NewRecorder()
		h.ServeHTTP(out, r)
		return out
	}
	for _, tc := range []struct {
		routes  http.Handler
		enabled bool
	}{{without, false}, {with, true}} {
		out := get(tc.routes, "/api/v1/entities")
		var result []struct {
			ID   int64    `json:"id"`
			Caps []string `json:"capacidades"`
		}
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &result) != nil {
			t.Fatal("ordinary discovery failed", out.Code)
		}
		ids := []int64{}
		for _, row := range result {
			ids = append(ids, row.ID)
			want := tc.enabled && row.ID != 2
			if slices.Contains(row.Caps, "sell_pos") != want {
				t.Fatal("POS link capability outside actual role/feature", row.ID)
			}
		}
		if !slices.Equal(ids, []int64{1, 2, 4, 5}) {
			t.Fatal("discovery scope changed", ids)
		}
	}
	out := get(with, "/api/v1/entities/1/outlets")
	var outlets []struct {
		ID int64 `json:"id"`
	}
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &outlets) != nil || len(outlets) != 1 || outlets[0].ID != 10 {
		t.Fatal("ungranted or inactive branch appeared", out.Code)
	}
	for _, path := range []string{"/api/v1/entities/3/outlets", "/api/v1/entities/1/outlets/11/pos/catalog", "/api/v1/entities/3/outlets/30/pos/catalog", "/api/v1/mcp/me"} {
		if out := get(with, path); out.Code != 404 {
			t.Fatal("unexpected authorized scope", path, out.Code)
		}
	}
}
