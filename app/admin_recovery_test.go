package main

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSignInModeRequiresReadyRecoveryAndExplicitProviders(t *testing.T) {
	ready := []string{providerAuthMigration, adminRecoveryMigration}
	if err := validateAdminRecovery(false, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := validateAdminRecovery(true, false, ready); err != errAdminRecoveryHTTPS {
		t.Fatal(err)
	}
	if err := validateAdminRecovery(true, true, ready[:1]); err != errAdminRecoverySchema {
		t.Fatal(err)
	}
	config := func(names ...string) *hostedProviderAuth {
		a := &hostedProviderAuth{providers: map[string]*providerOIDC{}}
		for _, name := range names {
			a.providers[name] = &providerOIDC{}
		}
		return a
	}
	for _, tc := range []struct {
		name                         string
		recovery, strict, googleOnly bool
		migrations                   []string
		providers                    *hostedProviderAuth
		want                         error
	}{
		{"compatible default", false, false, false, nil, nil, nil},
		{"strict no recovery", false, true, false, ready, config("google", "microsoft"), errProviderOnlyUnsafe},
		{"strict no configuration", true, true, false, ready, nil, errProviderOnlyUnsafe},
		{"strict no silent fallback", true, true, false, ready, config("google"), errProviderOnlyUnsafe},
		{"strict work is not personal", true, true, false, ready, config("google", "microsoft-work"), errProviderOnlyUnsafe},
		{"strict no provider migration", true, true, false, ready[1:], config("google", "microsoft"), errProviderOnlyUnsafe},
		{"strict both", true, true, false, ready, config("google", "microsoft"), nil},
		{"strict work optional", true, true, false, ready, config("google", "microsoft", "microsoft-work"), nil},
		{"explicit google", true, true, true, ready, config("google"), nil},
		{"explicit google rejects additional personal", true, true, true, ready, config("google", "microsoft"), errGoogleOnlyMode},
		{"explicit google rejects work", true, true, true, ready, config("google", "microsoft-work"), errGoogleOnlyMode},
		{"explicit google rejects Microsoft alone", true, true, true, ready, config("microsoft"), errGoogleOnlyMode},
		{"explicit google requires recovery", false, true, true, ready, config("google"), errGoogleOnlyMode},
		{"explicit google requires provider migration", true, true, true, ready[1:], config("google"), errGoogleOnlyMode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validateProviderSignIn(tc.recovery, tc.strict, tc.googleOnly, tc.migrations, tc.providers); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPostgresAdminRecoveryAndProviderOnlyRealm(t *testing.T) {
	ctx, db := testPostgresDB(t)
	const publicMigrationCount = 17
	if len(postgresMigrationNames) < publicMigrationCount ||
		postgresMigrationNames[publicMigrationCount-1] != "017_mcp_reservation_cancel_proposals.sql" {
		t.Fatal("must rehearse the upgrade from public reservation-cancellation schema 017")
	}
	if err := migratePostgresThrough(ctx, db, postgresMigrationNames[:publicMigrationCount]); err != nil {
		t.Fatal(err)
	}
	if err := verifyLocalAdminRecoveryAccount(ctx, db); err == nil {
		t.Fatal("allowed transition with no recovery account")
	}
	const password = "local-synthetic-admin-password"
	if _, err := db.ExecContext(ctx, `INSERT INTO users(username,password,active,staff,superuser) VALUES
		('root-fixture',$1,TRUE,TRUE,TRUE),('staff-fixture',$1,TRUE,TRUE,FALSE),
		('disabled-fixture',$1,FALSE,TRUE,TRUE),('nostaff-fixture',$1,TRUE,FALSE,TRUE)`, encodePassword(password)); err != nil {
		t.Fatal(err)
	}
	if err := verifyLocalAdminRecoveryAccount(ctx, db); err != nil {
		t.Fatal(err)
	}
	const origin = "https://example.com"
	classic := (&app{db: db, host: "example.com", enableMCP: true}).routes()
	type jar map[string]*http.Cookie
	request := func(h http.Handler, method, path, contentType, body, source string, cookies jar) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body)).WithContext(ctx)
		if source != "" {
			r.Header.Set("Origin", source)
		}
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		for _, c := range cookies {
			r.AddCookie(c)
			if c.Name == "csrftoken" {
				r.Header.Set("X-CSRFToken", c.Value)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	update := func(c jar, w *httptest.ResponseRecorder) {
		t.Helper()
		for _, cookie := range w.Result().Cookies() {
			if cookie.MaxAge < 0 {
				delete(c, cookie.Name)
			} else {
				c[cookie.Name] = cookie
			}
		}
	}
	expect := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("got %d want %d", w.Code, status)
		}
	}
	classicCookies := jar{}
	update(classicCookies, request(classic, "GET", "/api/v1/auth/csrf", "", "", "", nil))
	loginBody := `{"usuario":"root-fixture","clave":"` + password + `"}`
	w := request(classic, "POST", "/api/v1/auth/login", "application/json", loginBody, origin, classicCookies)
	expect(w, 200)
	update(classicCookies, w)
	if classicCookies["sessionid"] == nil {
		t.Fatal("default local login stopped working")
	}
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := verifyPostgresMigrations(ctx, db); err != nil {
		t.Fatal(err)
	}
	expect(request(classic, "GET", "/api/v1/auth/me", "", "", "", classicCookies), 200)
	var method string
	if err := db.QueryRowContext(ctx, "SELECT auth_method FROM sessions").Scan(&method); err != nil || method != "password" {
		t.Fatal(method, err)
	}

	rehearsal := (&app{db: db, host: "example.com", adminRecovery: true, enableMCP: true}).routes()
	expect(request(rehearsal, "GET", "/api/v1/auth/me", "", "", "", classicCookies), 200)
	expect(request(rehearsal, "GET", "/admin/", "", "", "", classicCookies), 302)
	a := &app{db: db, host: "example.com", adminRecovery: true, providerOnly: true, enableMCP: true,
		providerAuth: &hostedProviderAuth{host: "example.com", origin: origin}}
	router := a.routes()
	expect(request(router, "POST", "/api/v1/auth/login", "application/json", loginBody, origin, classicCookies), 403)
	expect(request(router, "GET", "/api/v1/auth/me", "", "", "", classicCookies), 401)
	expect(request(router, "GET", "/admin/", "", "", "", classicCookies), 302)

	w = httptest.NewRecorder()
	p := httptest.NewRequest("GET", origin+"/synthetic-verified-provider", nil).WithContext(ctx)
	if err := a.startVerifiedProviderSession(w, p, verifiedProviderIdentity{"google", "https://accounts.google.com", "isolated-fixture"}); err != nil {
		t.Fatal(err)
	}
	providerCookies := jar{}
	update(providerCookies, w)
	expect(request(router, "GET", "/api/v1/auth/me", "", "", "", providerCookies), 200)
	expect(request(router, "GET", "/admin/", "", "", "", providerCookies), 302)
	var providerSessions int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE auth_method='provider'").Scan(&providerSessions); err != nil || providerSessions != 1 {
		t.Fatal(providerSessions, err)
	}

	adminCookies := jar{}
	update(adminCookies, request(router, "GET", "/admin/login/", "", "", "", nil))
	c := adminCookies[adminRecoveryCSRF]
	if c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/admin/" || adminCookies["csrftoken"] != nil {
		t.Fatal("bad admin CSRF cookie")
	}
	form := func(name, pw, csrf string) string {
		return url.Values{"username": {name}, "password": {pw}, "csrfmiddlewaretoken": {csrf}}.Encode()
	}
	const formType = "application/x-www-form-urlencoded"
	expect(request(router, "POST", "/admin/login/", formType, form("root-fixture", password, c.Value), "https://other.invalid", adminCookies), 403)
	expect(request(router, "POST", "/admin/login/", formType, form("root-fixture", password, classicCookies["csrftoken"].Value), origin, classicCookies), 403)
	for _, name := range []string{"staff-fixture", "disabled-fixture", "nostaff-fixture"} {
		w := request(router, "POST", "/admin/login/", formType, form(name, password, c.Value), origin, adminCookies)
		expect(w, 200)
		page := w.Body.String()
		if !strings.Contains(page, `id="admin-login-error" role="alert"`) ||
			strings.Count(page, `aria-invalid="true" aria-describedby="admin-login-error"`) != 2 ||
			!strings.Contains(page, `autocomplete="username" required autofocus`) || strings.Contains(page, password) {
			t.Fatal("rejected administrative credentials must share an alert without echoing the password")
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == adminRecoveryCookie {
				t.Fatal("wrong role obtained recovery cookie")
			}
		}
	}
	fresh := request(router, "GET", "/admin/login/", "", "", "", adminCookies)
	expect(fresh, 200)
	if strings.Contains(fresh.Body.String(), "admin-login-error") || strings.Contains(fresh.Body.String(), "aria-invalid") ||
		strings.Contains(fresh.Body.String(), "autofocus") {
		t.Fatal("fresh login retained the previous rejection")
	}
	// Hold two ordinary provider requests while exercising real recovery sign-in.
	started, release, providerDone := make(chan struct{}, 2), make(chan struct{}), make(chan int, 2)
	finishProviderWork := sync.OnceFunc(func() { close(release) })
	defer finishProviderWork()
	held := a.providerLoginRoute(func(w http.ResponseWriter, r *http.Request) error {
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return r.Context().Err()
		}
		w.WriteHeader(200)
		return nil
	})
	for range 2 {
		go func() {
			providerDone <- request(held, "POST", "/synthetic-provider", "", "", origin, nil).Code
		}()
	}
	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("provider fixtures did not start")
		}
	}
	expect(request(held, "POST", "/synthetic-provider", "", "", origin, nil), 429)
	w = request(router, "POST", "/admin/login/", formType, form("root-fixture", password, c.Value), origin, adminCookies)
	expect(w, 302)
	finishProviderWork()
	for range 2 {
		select {
		case status := <-providerDone:
			if status != 200 {
				t.Fatalf("provider work changed status after release: %d", status)
			}
		case <-ctx.Done():
			t.Fatal("provider fixtures did not finish")
		}
	}
	update(adminCookies, w)
	raw := adminCookies[adminRecoveryCookie]
	if raw == nil || !raw.Secure || !raw.HttpOnly || raw.Path != "/admin/" || raw.SameSite != http.SameSiteStrictMode ||
		adminCookies["sessionid"] != nil || adminCookies["csrftoken"] != nil {
		t.Fatal("recovery emitted normal-session credentials")
	}
	expect(request(router, "GET", "/admin/", "", "", "", adminCookies), 200)
	expect(request(router, "GET", "/api/v1/auth/me", "", "", "", adminCookies), 401)
	expect(request(router, "GET", "/api/v1/entities", "", "", "", adminCookies), 401)
	copiedRecovery := jar{adminRecoveryCookie: raw, "csrftoken": providerCookies["csrftoken"]}
	expect(request(router, "POST", "/api/v1/auth/mcp-token", "application/json", `{"entity_id":1}`, origin, copiedRecovery), 401)
	sessions := 0
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sessions").Scan(&sessions); err != nil || sessions != 2 {
		t.Fatal(sessions, err)
	}

	newPassword := "Different-private-fixture-4!"
	change := url.Values{"old_password": {password}, "new_password1": {newPassword}, "new_password2": {newPassword},
		"csrfmiddlewaretoken": {adminCookies[adminRecoveryCSRF].Value}}
	w = request(router, "POST", adminPasswordPath, formType, change.Encode(), origin, adminCookies)
	expect(w, 302)
	if w.Header().Get("Location") != adminPasswordDone {
		t.Fatal("password-change failed to rotate realm")
	}
	update(adminCookies, w)
	if adminCookies[adminRecoveryCookie].Value == raw.Value {
		t.Fatal("recovery token not rotated")
	}
	expect(request(router, "GET", "/admin/", "", "", "", jar{adminRecoveryCookie: raw}), 302)
	expect(request(router, "GET", adminPasswordDone, "", "", "", adminCookies), 200)
	w = request(router, "POST", "/admin/logout/", formType,
		url.Values{"csrfmiddlewaretoken": {adminCookies[adminRecoveryCSRF].Value}}.Encode(), origin, adminCookies)
	expect(w, 200)
	if !strings.Contains(w.Body.String(), "Sesión cerrada") {
		t.Fatal("logout not rendered")
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM admin_recovery_sessions").Scan(&sessions); err != nil || sessions != 0 {
		t.Fatal(sessions, err)
	}
	update(adminCookies, w)
	if adminCookies[adminRecoveryCookie] != nil || adminCookies[adminRecoveryCSRF] != nil {
		t.Fatal("admin cookies did not clear")
	}
	expect(request(router, "GET", "/api/v1/auth/me", "", "", "", providerCookies), 200)

	update(adminCookies, request(router, "GET", "/admin/login/", "", "", "", nil))
	w = request(router, "POST", "/admin/login/", formType, form("root-fixture", newPassword, adminCookies[adminRecoveryCSRF].Value), origin, adminCookies)
	expect(w, 302)
	update(adminCookies, w)
	hash := sha256.Sum256([]byte(adminCookies[adminRecoveryCookie].Value))
	if _, err := db.ExecContext(ctx, "UPDATE admin_recovery_sessions SET expires=$1 WHERE token_hash=$2", time.Now().Add(-time.Second).Unix(), hash[:]); err != nil {
		t.Fatal(err)
	}
	w = request(router, http.MethodGet, "/admin/", "", "", "", adminCookies)
	expect(w, 302)
	update(adminCookies, w)
	if adminCookies[adminRecoveryCookie] != nil {
		t.Fatal("expired recovery cookie not cleared")
	}
	w = request(router, "POST", "/admin/logout/", formType,
		url.Values{"csrfmiddlewaretoken": {adminCookies[adminRecoveryCSRF].Value}}.Encode(), origin, adminCookies)
	expect(w, 200)
	update(adminCookies, w)
	if adminCookies[adminRecoveryCSRF] != nil {
		t.Fatal("expired recovery logout did not clear CSRF")
	}
}
