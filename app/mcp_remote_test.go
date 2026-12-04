package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type remoteTestTransport struct {
	router http.Handler
	token  string
}

func (tr remoteTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+tr.token)
	w := httptest.NewRecorder()
	tr.router.ServeHTTP(w, r)
	return w.Result(), nil
}

func TestPostgresRemoteMCPBrowserConsentAndScopedTools(t *testing.T) {
	ctx, db := testPostgresDB(t)
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	const password = "isolated tool owner password"
	if _, err := db.ExecContext(ctx, `INSERT INTO users(id,username,password,active,staff,superuser)
	  VALUES (1,'mcp-owner',$1,TRUE,FALSE,FALSE)`, encodePassword(password)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
	  INSERT INTO entities(id,name,cuit,active) VALUES(1,'Business','00000000001',TRUE),(2,'Other','00000000002',TRUE);
	  INSERT INTO outlets(id,entity_id,name,active) VALUES(1,1,'Exact branch',TRUE),(2,1,'Second branch',TRUE),(3,2,'Private branch',TRUE);
	  INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES(1,1,1,'purchasing',TRUE);
	  INSERT INTO outlet_grants VALUES(1,1),(1,2)`); err != nil {
		t.Fatal(err)
	}

	const origin = "https://example.com"
	router := (&app{db: db, host: "example.com", enableMCP: true, enableMCPRemote: true, enablePOS: true}).routes()
	cookies := postgresTestCookies(t, router, "mcp-owner", password)
	call := func(method, path, body, contentType, bearer string, browser []*http.Cookie, csrf bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", contentType)
		for _, cookie := range browser {
			r.AddCookie(cookie)
			if csrf && cookie.Name == "csrftoken" {
				r.Header.Set("X-CSRFToken", cookie.Value)
				r.Header.Set("Origin", origin)
			}
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: status %d, expected %d", method, strings.Split(path, "?")[0], w.Code, want)
		}
		return w
	}

	unauthorized := call("POST", "/mcp", "", "", "", cookies, false, 401)
	if !strings.Contains(unauthorized.Header().Get("WWW-Authenticate"), origin+remoteResourceMetadata) {
		t.Fatal("missing metadata challenge")
	}
	call("GET", remoteResourceMetadata, "", "", "", nil, false, 200)
	metadata := call("GET", "/.well-known/oauth-authorization-server", "", "", "", nil, false, 200)
	if !strings.Contains(metadata.Body.String(), `"client_id_metadata_document_supported":true`) {
		t.Fatal("missing fixed client metadata support")
	}

	for _, clientID := range []string{"turnate-claude", "turnate-codex", antigravityClientID} {
		t.Run(clientID, func(t *testing.T) {
			callback := "http://localhost:42490/callback"
			if clientID == "turnate-codex" {
				callback = "http://127.0.0.1:42490/callback/lfnH6SKHrH58"
			}
			if clientID == antigravityClientID {
				callback = antigravityCallback
			}
			const media = "application/x-www-form-urlencoded"
			verifier := newProviderRandom()
			hash := sha256.Sum256([]byte(verifier))
			state := newProviderRandom()
			q := url.Values{
				"client_id": {clientID}, "redirect_uri": {callback}, "state": {state},
				"resource": {origin + "/mcp"}, "response_type": {"code"},
				"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])},
			}
			q.Set("redirect_uri", "https://elsewhere.invalid/callback")
			call("GET", remoteAuthorizePath+"?"+q.Encode(), "", "", "", nil, false, 422)
			if clientID == antigravityClientID {
				q.Set("redirect_uri", "http://localhost:42490/callback")
				call("GET", remoteAuthorizePath+"?"+q.Encode(), "", "", "", nil, false, 422)
				q.Set("redirect_uri", antigravityCallback+"?next=https://elsewhere.invalid")
				call("GET", remoteAuthorizePath+"?"+q.Encode(), "", "", "", nil, false, 422)
			} else {
				q.Set("redirect_uri", antigravityCallback)
				call("GET", remoteAuthorizePath+"?"+q.Encode(), "", "", "", nil, false, 422)
			}
			q.Set("redirect_uri", callback)
			r := call("GET", remoteAuthorizePath+"?"+q.Encode(), "", "", "", nil, false, 303)
			pending := r.Result().Cookies()
			if len(pending) != 1 || !pending[0].Secure || !pending[0].HttpOnly || pending[0].Name != remoteMCPCookie {
				t.Fatal("unsafe pending cookie")
			}
			call("GET", remoteConsentPath, "", "", "", pending, false, 401)
			browser := append(append([]*http.Cookie(nil), cookies...), pending...)
			var pendingFlow struct {
				RequestID string `json:"request_id"`
			}
			pendingResult := call("GET", remoteConsentPath, "", "", "", browser, false, 200)
			if err := json.Unmarshal(pendingResult.Body.Bytes(), &pendingFlow); err != nil || !providerRandom(pendingFlow.RequestID) {
				t.Fatal("invalid consent metadata")
			}
			body := fmt.Sprintf(`{"request_id":%q,"entity_id":1,"outlet_id":1}`, pendingFlow.RequestID)
			call("POST", remoteConsentPath, body, "application/json", "", browser, false, 403)
			badBranch := fmt.Sprintf(`{"request_id":%q,"entity_id":2,"outlet_id":3}`, pendingFlow.RequestID)
			call("POST", remoteConsentPath, badBranch, "application/json", "", browser, true, 404)
			result := call("POST", remoteConsentPath, body, "application/json", "", browser, true, 200)
			var approval struct{ Redirect string }
			if err := json.Unmarshal(result.Body.Bytes(), &approval); err != nil {
				t.Fatal(err)
			}
			redirect, err := url.Parse(approval.Redirect)
			if err != nil || !strings.HasPrefix(approval.Redirect, callback+"?") || redirect.Query().Get("state") != state {
				t.Fatal("incorrect confidential redirect")
			}
			code := redirect.Query().Get("code")
			if !providerRandom(code) {
				t.Fatal("missing authorization code")
			}
			form := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code}, "redirect_uri": {callback}, "code_verifier": {newProviderRandom()}, "resource": {origin + "/mcp"}}
			call("POST", remoteTokenPath, form.Encode(), media, "", nil, false, 400)
			form.Set("code_verifier", verifier)
			exchange := call("POST", remoteTokenPath, form.Encode(), media, "", nil, false, 200)
			call("POST", remoteTokenPath, form.Encode(), media, "", nil, false, 400)
			var credentials struct {
				Token string `json:"access_token"`
			}
			if err := json.Unmarshal(exchange.Body.Bytes(), &credentials); err != nil || !providerRandom(credentials.Token) {
				t.Fatal("unexpected token result")
			}

			call("GET", "/api/v1/mcp/me", "", "", credentials.Token, nil, false, 401)
			legacy := call("POST", "/api/v1/auth/mcp-token", `{"entity_id":1,"outlet_id":1}`, "application/json", "", cookies, true, 201)
			var key readCredential
			if err = json.Unmarshal(legacy.Body.Bytes(), &key); err != nil {
				t.Fatal(err)
			}
			call("POST", "/mcp", "", "", key.Token, nil, false, 401)

			client := mcp.NewClient(&mcp.Implementation{Name: "tool-qa", Version: "1"}, nil)
			session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
				Endpoint: origin + "/mcp", DisableStandaloneSSE: true,
				HTTPClient: &http.Client{Transport: remoteTestTransport{router, credentials.Token}},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			branch, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "gomar_list_outlets", Arguments: map[string]any{"entity_id": 1}})
			if err != nil || branch.IsError {
				t.Fatal("authorized branch read failed", err)
			}
			data, _ := json.Marshal(branch)
			if !strings.Contains(string(data), "Exact branch") || strings.Contains(string(data), "Second branch") {
				t.Fatal("wrong outlet scope")
			}
			forbidden, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "gomar_list_outlets", Arguments: map[string]any{"entity_id": 2}})
			if err != nil || !forbidden.IsError {
				t.Fatal("cross-business read passed")
			}
			otherOutlet, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name: "gomar_sales_summary", Arguments: map[string]any{"entity_id": 1, "outlet_id": 2, "period": "this_month"},
			})
			if err != nil || !otherOutlet.IsError {
				t.Fatal("cross-outlet read passed")
			}
			var id int64
			if err := db.QueryRowContext(ctx, `SELECT max(id) FROM mcp_read_tokens WHERE id<>$1`, key.ID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			call("DELETE", fmt.Sprintf("/api/v1/auth/mcp-token/%d", id), "", "", "", cookies, true, 204)
			call("POST", "/mcp", "", "", credentials.Token, nil, false, 401)
		})
	}
}
