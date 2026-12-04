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
	"time"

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
	  INSERT INTO memberships(id,user_id,entity_id,role,active) VALUES(1,1,1,'administration',TRUE);
	  INSERT INTO outlet_grants VALUES(1,1),(1,2);
	  INSERT INTO suppliers(id,entity_id,name,cuit,active) VALUES(1,1,'Synthetic supplier','30711111111',TRUE);
	  INSERT INTO pos_products(id,outlet_id,current_revision) VALUES(1,1,1);
	  INSERT INTO pos_product_versions(product_id,outlet_id,revision,name,price_minor,active) VALUES(1,1,1,'Synthetic product',1000,TRUE);
	  INSERT INTO stock_outlets VALUES(1,TRUE);
	  INSERT INTO stock_products VALUES(1,1,TRUE,8)`); err != nil {
		t.Fatal(err)
	}

	const origin = "https://example.com"
	now := time.Now().UTC().Truncate(time.Second)
	newRouter := func() http.Handler {
		return (&app{db: db, host: "example.com", enableMCP: true, enableMCPRemote: true, enablePOS: true,
			enableMCPDocumentProposals: true, enableStock: true, enableMCPStockReceiptProposals: true,
			mcpClock: func() time.Time { return now }}).routes()
	}
	router := newRouter()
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
			if clientID != antigravityClientID {
				q.Set("scope", remoteMCPScope)
			}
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
			canPropose := clientID == antigravityClientID
			body := fmt.Sprintf(`{"request_id":%q,"entity_id":1,"outlet_id":1,"can_propose":%t}`, pendingFlow.RequestID, canPropose)
			if !canPropose {
				widened := fmt.Sprintf(`{"request_id":%q,"entity_id":1,"outlet_id":1,"can_propose":true}`, pendingFlow.RequestID)
				call("POST", remoteConsentPath, widened, "application/json", "", browser, true, 403)
			}
			if pending[0].MaxAge != int(remoteConsentLifetime.Seconds()) {
				t.Fatal("pending cookie does not match the consent lifetime")
			}
			const staleDetail = "Esta solicitud venció o fue reemplazada."
			for _, stale := range [][]*http.Cookie{
				cookies,
				append(append([]*http.Cookie(nil), cookies...), call("GET", remoteAuthorizePath+"?"+q.Encode(), "", "", "", nil, false, 303).Result().Cookies()...),
			} {
				if response := call("POST", remoteConsentPath, body, "application/json", "", stale, true, 409); !strings.Contains(response.Body.String(), staleDetail) {
					t.Fatal("lost or replaced request did not explain how to restart")
				}
			}
			originalTime := now
			now = now.Add(remoteConsentLifetime)
			if response := call("POST", remoteConsentPath, body, "application/json", "", browser, true, 409); !strings.Contains(response.Body.String(), staleDetail) {
				t.Fatal("expired request did not explain how to restart")
			}
			now = originalTime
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
			approvedAt := now
			now = approvedAt.Add(remoteCodeLifetime)
			expired := call("POST", remoteTokenPath, form.Encode(), media, "", nil, false, 400)
			if !strings.Contains(expired.Body.String(), "The authorization code expired.") {
				t.Fatal("expired authorization code did not explain the failure")
			}
			now = approvedAt.Add(2 * time.Minute)
			exchange := call("POST", remoteTokenPath, form.Encode(), media, "", nil, false, 200)
			call("POST", remoteTokenPath, form.Encode(), media, "", nil, false, 400)
			var credentials struct {
				Token   string `json:"access_token"`
				Refresh string `json:"refresh_token"`
				Expires int    `json:"expires_in"`
				Scope   string `json:"scope"`
			}
			if err := json.Unmarshal(exchange.Body.Bytes(), &credentials); err != nil || !providerRandom(credentials.Token) ||
				!providerRandom(credentials.Refresh) || credentials.Expires != 900 {
				t.Fatal("unexpected token result")
			}
			wantScope := remoteMCPScope
			if canPropose {
				wantScope += " " + remoteMCPProposalScope
			}
			if credentials.Scope != wantScope {
				t.Fatal("token scope does not match the approved access")
			}

			call("GET", "/api/v1/mcp/me", "", "", credentials.Token, nil, false, 401)
			call("GET", "/api/v1/mcp/me", "", "", remoteInternalToken(credentials.Token), nil, false, 401)
			call("POST", "/mcp", "", "", credentials.Refresh, nil, false, 401)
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
			const stockTool = "gomar_propose_stock_receipt"
			const invoiceTool = "gomar_propose_document_draft"
			tools, err := session.ListTools(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			var stockListed, invoiceListed bool
			for _, tool := range tools.Tools {
				stockListed = stockListed || tool.Name == stockTool
				invoiceListed = invoiceListed || tool.Name == invoiceTool
			}
			if stockListed != canPropose || invoiceListed != canPropose {
				t.Fatal("proposal tools do not match the connection consent")
			}
			if !canPropose {
				denied, err := session.CallTool(ctx, &mcp.CallToolParams{Name: stockTool, Arguments: map[string]any{
					"entity_id": 1, "outlet_id": 1, "request_id": "88888888-1111-4333-8444-000000000009",
					"receipt": map[string]any{"product_id": 1, "quantity": 3},
				}})
				if err == nil && !denied.IsError {
					t.Fatal("read-only connection queued a proposal")
				}
			}
			if canPropose {
				const requestID = "88888888-1111-4333-8444-000000000001"
				stock := map[string]any{"entity_id": 1, "outlet_id": 1, "request_id": requestID,
					"receipt": map[string]any{"product_id": 1, "quantity": 3}}
				call("POST", "/api/v1/mcp/entities/1/outlets/1/stock-receipt-proposals",
					fmt.Sprintf(`{"request_id":%q,"receipt":{"product_id":1,"quantity":3}}`, requestID),
					"application/json", remoteInternalToken(credentials.Token), nil, false, 401)
				stock["outlet_id"] = 2
				denied, err := session.CallTool(ctx, &mcp.CallToolParams{Name: stockTool, Arguments: stock})
				if err != nil || !denied.IsError {
					t.Fatal("hosted grant wrote across outlets", err)
				}
				stock["outlet_id"], stock["entity_id"] = 1, 2
				denied, err = session.CallTool(ctx, &mcp.CallToolParams{Name: stockTool, Arguments: stock})
				if err != nil || !denied.IsError {
					t.Fatal("hosted grant wrote across businesses", err)
				}
				stock["entity_id"] = 1
				invoiceRaw := strings.Replace(proposalInvoiceFixture, " a ", "A", 1)
				invoice := map[string]any{"entity_id": 1, "outlet_id": 1, "request_id": requestID, "draft": json.RawMessage(invoiceRaw)}
				for _, proposal := range []struct {
					tool, workflow string
					input          map[string]any
				}{
					{stockTool, "stock-receipt-proposals", stock},
					{invoiceTool, "document-draft-proposals", invoice},
				} {
					result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: proposal.tool, Arguments: proposal.input})
					if err != nil || result.IsError {
						t.Fatalf("could not submit %s: %v (%+v)", proposal.tool, err, result)
					}
					data, _ := json.Marshal(result.StructuredContent)
					var receipt struct {
						ID     int64
						Status string
					}
					if err := json.Unmarshal(data, &receipt); err != nil || receipt.ID <= 0 || receipt.Status != "pending" {
						t.Fatal("invalid proposal receipt", err)
					}
					path := fmt.Sprintf("/api/v1/entities/1/outlets/1/%s/%d", proposal.workflow, receipt.ID)
					var preview struct{ Digest string }
					w := call("GET", path, "", "", "", cookies, true, 200)
					if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || preview.Digest == "" {
						t.Fatal("missing native preview", err)
					}
					decision := fmt.Sprintf(`{"decision":"approve","digest":%q,"confirm":true}`, preview.Digest)
					call("POST", path+"/decision", decision, "application/json", credentials.Token, nil, false, 403)
					call("POST", path+"/decision", decision, "application/json", "", cookies, true, 200)
				}
				var quantity, drafts int
				if err := db.QueryRowContext(ctx, `SELECT (SELECT coalesce(sum(delta),0) FROM stock_movements),
					(SELECT count(*) FROM documents WHERE outlet_id=1)`).Scan(&quantity, &drafts); err != nil || quantity != 3 || drafts != 1 {
					t.Fatal("approved proposal did not apply", quantity, drafts, err)
				}

				// Use a second grant so revocation can be checked independently of
				// the original connection's refresh and idle-expiry tests below.
				a := &app{db: db, mcpClock: func() time.Time { return now }}
				var owner user
				if err := db.QueryRowContext(ctx, `SELECT id,password FROM users WHERE id=1`).Scan(&owner.id, &owner.password); err != nil {
					t.Fatal(err)
				}
				revokeToken := newProviderRandom()
				outlet := int64(1)
				revokeGrant, err := a.createReadCredentialWithRenewal(ctx, owner, 1, &outlet, remoteInternalToken(revokeToken), &remoteReadRenewal{
					client: clientID, hash: sha256.Sum256([]byte(newProviderRandom())), canPropose: true,
				})
				if err != nil {
					t.Fatal(err)
				}
				revokeSession, err := client.Connect(ctx, &mcp.StreamableClientTransport{
					Endpoint: origin + "/mcp", DisableStandaloneSSE: true,
					HTTPClient: &http.Client{Transport: remoteTestTransport{router, revokeToken}},
				}, nil)
				if err != nil {
					t.Fatal(err)
				}
				stock["request_id"] = "88888888-1111-4333-8444-000000000002"
				pending, err := revokeSession.CallTool(ctx, &mcp.CallToolParams{Name: stockTool, Arguments: stock})
				revokeSession.Close()
				if err != nil || pending.IsError {
					t.Fatal("could not prepare the revocation fixture", err)
				}
				data, _ := json.Marshal(pending.StructuredContent)
				var receipt struct{ ID int64 }
				if err := json.Unmarshal(data, &receipt); err != nil || receipt.ID <= 0 {
					t.Fatal("invalid pending proposal", err)
				}
				const listPath = "/api/v1/entities/1/outlets/1/stock-receipt-proposals"
				itemPath := fmt.Sprintf("%s/%d", listPath, receipt.ID)
				var preview struct{ Digest string }
				w := call("GET", itemPath, "", "", "", cookies, true, 200)
				if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || preview.Digest == "" {
					t.Fatal("missing proposal digest to check revocation", err)
				}
				call("DELETE", fmt.Sprintf("/api/v1/auth/mcp-token/%d", revokeGrant.ID), "", "", "", cookies, true, 204)
				w = call("GET", listPath, "", "", "", cookies, true, 200)
				if !strings.Contains(w.Body.String(), `"status":"revoked"`) {
					t.Fatal("proposal list did not reflect the revoked connection")
				}
				decision := fmt.Sprintf(`{"decision":"approve","digest":%q,"confirm":true}`, preview.Digest)
				call("POST", itemPath+"/decision", decision, "application/json", "", cookies, true, 410)
			}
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

			refreshForm := url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID},
				"refresh_token": {credentials.Refresh}, "resource": {origin + "/mcp"}}
			refreshForm.Set("client_id", "wrong-client")
			call("POST", remoteTokenPath, refreshForm.Encode(), media, "", nil, false, 400)
			refreshForm.Set("client_id", clientID)
			refreshForm.Set("resource", "https://elsewhere.invalid/mcp")
			call("POST", remoteTokenPath, refreshForm.Encode(), media, "", nil, false, 400)
			refreshForm.Set("resource", origin+"/mcp")
			refreshForm.Set("scope", "gomar:write")
			call("POST", remoteTokenPath, refreshForm.Encode(), media, "", nil, false, 400)
			if !canPropose {
				refreshForm.Set("scope", remoteMCPScope+" "+remoteMCPProposalScope)
				call("POST", remoteTokenPath, refreshForm.Encode(), media, "", nil, false, 400)
			}
			refreshForm.Del("scope")

			router = newRouter()
			call("GET", "/mcp", "", "", credentials.Token, nil, false, 405)
			now = now.Add(mcpTokenLifetime)
			call("GET", "/mcp", "", "", credentials.Token, nil, false, 401)
			renewed := credentials
			if r := call("POST", remoteTokenPath, refreshForm.Encode(), media, "", nil, false, 200); json.Unmarshal(r.Body.Bytes(), &renewed) != nil ||
				renewed.Token == credentials.Token || renewed.Refresh == credentials.Refresh || renewed.Expires != 900 || renewed.Scope != wantScope {
				t.Fatal("missing rotated access and refresh tokens")
			}
			call("GET", "/mcp", "", "", renewed.Token, nil, false, 405)
			call("GET", "/mcp", "", "", credentials.Token, nil, false, 401)
			renewedSession, err := client.Connect(ctx, &mcp.StreamableClientTransport{
				Endpoint: origin + "/mcp", DisableStandaloneSSE: true,
				HTTPClient: &http.Client{Transport: remoteTestTransport{router, renewed.Token}},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			renewedBranch, err := renewedSession.CallTool(ctx, &mcp.CallToolParams{
				Name: "gomar_list_outlets", Arguments: map[string]any{"entity_id": 1},
			})
			renewedSession.Close()
			if err != nil || renewedBranch.IsError {
				t.Fatal("renewed connection cannot read its branch", err)
			}
			renewedData, _ := json.Marshal(renewedBranch)
			if !strings.Contains(string(renewedData), "Exact branch") || strings.Contains(string(renewedData), "Second branch") {
				t.Fatal("renewal changed branch scope")
			}
			listed := call("GET", "/api/v1/entities/1/outlets/1/mcp-read-access", "", "", "", cookies, false, 200)
			if !strings.Contains(listed.Body.String(), remoteClientName(clientID)) {
				t.Fatal("the hosted connection is missing from the revocation list")
			}
			nextForm := url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {renewed.Refresh}}

			switch clientID {
			case "turnate-claude":
				if _, err := db.ExecContext(ctx, `UPDATE outlets SET active=FALSE WHERE id=1`); err != nil {
					t.Fatal(err)
				}
				call("POST", remoteTokenPath, nextForm.Encode(), media, "", nil, false, 400)
				call("GET", "/mcp", "", "", renewed.Token, nil, false, 401)
				if _, err := db.ExecContext(ctx, `UPDATE outlets SET active=TRUE WHERE id=1`); err != nil {
					t.Fatal(err)
				}
			case "turnate-codex":
				call("POST", remoteTokenPath, refreshForm.Encode(), media, "", nil, false, 400)
				call("POST", remoteTokenPath, nextForm.Encode(), media, "", nil, false, 400)
				call("GET", "/mcp", "", "", renewed.Token, nil, false, 401)
			case antigravityClientID:
				now = now.Add(remoteRefreshIdleLifetime - time.Minute)
				last := call("POST", remoteTokenPath, nextForm.Encode(), media, "", nil, false, 200)
				if err := json.Unmarshal(last.Body.Bytes(), &renewed); err != nil {
					t.Fatal(err)
				}
				nextForm.Set("refresh_token", renewed.Refresh)
				now = now.Add(remoteRefreshIdleLifetime)
				call("POST", remoteTokenPath, nextForm.Encode(), media, "", nil, false, 400)
			}
			call("DELETE", fmt.Sprintf("/api/v1/auth/mcp-token/%d", id), "", "", "", cookies, true, 204)
			call("POST", "/mcp", "", "", renewed.Token, nil, false, 401)
			call("POST", remoteTokenPath, nextForm.Encode(), media, "", nil, false, 400)
		})
	}
}
