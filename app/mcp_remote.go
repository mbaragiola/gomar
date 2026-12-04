package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mbaragiola/gomar/app/internal/gomarmcp"
	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	remoteMCPPath          = "/mcp"
	remoteMCPScope         = "gomar:read"
	remoteMCPProposalScope = "gomar:propose"
	remoteMCPCookie        = "__Host-gomar-mcp-request"
	remoteAuthorizePath    = "/mcp-oauth/authorize"
	remoteTokenPath        = "/mcp-oauth/token"
	remoteResourceMetadata = "/.well-known/oauth-protected-resource/mcp"
	remoteConsentPath      = "/api/v1/auth/mcp-remote-consent"
	remoteConsentLifetime  = 30 * time.Minute
	remoteCodeLifetime     = 5 * time.Minute
)

type remoteGrant struct {
	client, callback, challenge, state string
	expires                            time.Time
	actor, entity, outlet              int64
	passwordDigest                     [32]byte
	canPropose                         bool
}

type remoteMCP struct {
	app              *app
	origin, resource string
	key              string
	mu               sync.Mutex
	grants           map[string]remoteGrant
}

func (a *app) registerRemoteMCP(handle func(string, http.Handler), add func(string, string, http.HandlerFunc), api http.Handler) {
	if !a.enableMCP || !a.enableMCPRemote {
		return
	}
	origin := "https://" + a.host
	g := &remoteMCP{app: a, origin: origin, resource: origin + remoteMCPPath, key: newProviderRandom(), grants: make(map[string]remoteGrant)}
	handle("GET "+remoteResourceMetadata, http.HandlerFunc(g.resourceMetadata))
	handle("GET /.well-known/oauth-protected-resource", http.HandlerFunc(g.resourceMetadata))
	handle("GET /.well-known/oauth-authorization-server", http.HandlerFunc(g.authorizationMetadata))
	handle("GET "+remoteAuthorizePath, http.HandlerFunc(g.authorize))
	handle("POST "+remoteTokenPath, http.HandlerFunc(g.exchange))
	add(remoteConsentPath, http.MethodGet, a.protected(g.consent))
	add(remoteConsentPath, http.MethodPost, a.protected(g.approve))
	handle(remoteMCPPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.serveMCP(w, r, api)
	}))
}

func (g *remoteMCP) resourceMetadata(w http.ResponseWriter, _ *http.Request) {
	jsonResponse(w, 200, map[string]any{
		"resource": g.resource, "authorization_servers": []string{g.origin},
		"bearer_methods_supported": []string{"header"}, "scopes_supported": g.supportedScopes(),
	})
}

func (g *remoteMCP) authorizationMetadata(w http.ResponseWriter, _ *http.Request) {
	jsonResponse(w, 200, map[string]any{
		"issuer": g.origin, "authorization_endpoint": g.origin + remoteAuthorizePath,
		"token_endpoint":           g.origin + remoteTokenPath,
		"response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"code_challenge_methods_supported":      []string{"S256"}, "scopes_supported": g.supportedScopes(),
		"client_id_metadata_document_supported": true,
	})
}

func (g *remoteMCP) supportedScopes() []string {
	scopes := []string{remoteMCPScope}
	if g.app.enableMCPDocumentProposals || g.app.stockReceiptProposalsEnabled() {
		scopes = append(scopes, remoteMCPProposalScope)
	}
	return scopes
}

func remoteScope(value string) (valid, proposes bool) {
	switch value {
	case "", remoteMCPScope:
		return true, false
	case remoteMCPScope + " " + remoteMCPProposalScope, remoteMCPProposalScope + " " + remoteMCPScope:
		return true, true
	}
	return false, false
}

const antigravityClientID = "https://antigravity.google/oauth/client-metadata.json"
const antigravityCallback = "https://antigravity.google/oauth-callback"

func remoteClientName(id string) string {
	switch id {
	case "turnate-codex":
		return "Codex"
	case "turnate-claude":
		return "Claude Code"
	case antigravityClientID:
		return "Antigravity Desktop"
	default:
		return ""
	}
}

func validRemoteCallback(clientID, raw string) bool {
	if clientID == antigravityClientID {
		return raw == antigravityCallback
	}
	u, err := url.Parse(raw)
	if len(raw) > 256 || err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	callbackPath := u.EscapedPath()
	if callbackPath != "/callback" {
		nonce, ok := strings.CutPrefix(callbackPath, "/callback/")
		if _, err := base64.RawURLEncoding.Strict().DecodeString(nonce); clientID != "turnate-codex" || !ok || len(nonce) != 12 || err != nil {
			return false
		}
	}
	port, err := strconv.Atoi(u.Port())
	return err == nil && port > 1023 && port <= 65535 && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

func singleOAuthValues(values url.Values) bool {
	for _, entries := range values {
		if len(entries) != 1 {
			return false
		}
	}
	return true
}

func (g *remoteMCP) validResource(value string) bool {
	return value == "" || value == g.resource
}

func (g *remoteMCP) authorize(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if len(r.URL.RawQuery) > 4096 {
		failure(w, badInput)
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	validScope, proposes := remoteScope(q.Get("scope"))
	client, callback, challenge, state := q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge"), q.Get("state")
	if err != nil || !singleOAuthValues(q) || remoteClientName(client) == "" || !validRemoteCallback(client, callback) ||
		q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || !providerRandom(challenge) ||
		len(state) < 16 || len(state) > 512 || !g.validResource(q.Get("resource")) ||
		!validScope || proposes && len(g.supportedScopes()) == 1 {
		failure(w, badInput)
		return
	}
	request, err := g.signRequest(remoteRequest{
		ID: newProviderRandom(), Client: client, Callback: callback,
		Challenge: challenge, State: state, Expires: g.app.tokenTime().Add(remoteConsentLifetime).Unix(),
		ProposalsAllowed: len(g.supportedScopes()) > 1 && (proposes || q.Get("scope") == ""),
	})
	if err != nil {
		failure(w, err)
		return
	}
	setRemoteCookie(w, request, int(remoteConsentLifetime.Seconds()))

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func setRemoteCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: remoteMCPCookie, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

type remoteRequest struct {
	ID, Client, Callback, Challenge, State string
	Expires                                int64
	ProposalsAllowed                       bool
}

func (g *remoteMCP) signRequest(request remoteRequest) (string, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data) + "." + base64.RawURLEncoding.EncodeToString(g.requestSignature(data)), nil
}

func (g *remoteMCP) requestSignature(data []byte) []byte {
	mac := hmac.New(sha256.New, []byte(g.key))
	mac.Write([]byte("gomar-remote-consent/v1:"))
	mac.Write(data)
	return mac.Sum(nil)
}

func (g *remoteMCP) browserRequest(r *http.Request) (remoteRequest, bool) {
	var request remoteRequest
	body, signature, ok := strings.Cut(cookieValue(r, remoteMCPCookie), ".")
	if !ok || len(body) > 4096 {
		return request, false
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(body)
	if err != nil {
		return request, false
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(signature)
	if err != nil || !hmac.Equal(sig, g.requestSignature(data)) || json.Unmarshal(data, &request) != nil {
		return remoteRequest{}, false
	}
	return request, request.Expires > g.app.tokenTime().Unix()
}

func (g *remoteMCP) consent(w http.ResponseWriter, r *http.Request, u user) error {
	request, ok := g.browserRequest(r)
	if u.employee || !ok {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	jsonResponse(w, 200, map[string]any{
		"client": remoteClientName(request.Client), "request_id": request.ID, "proposals_allowed": request.ProposalsAllowed,
	})
	return nil
}

func (g *remoteMCP) approve(w http.ResponseWriter, r *http.Request, u user) error {
	if u.employee {
		return forbiddenRole
	}
	var input struct {
		RequestID  string `json:"request_id"`
		Entity     int64  `json:"entity_id"`
		Outlet     int64  `json:"outlet_id"`
		CanPropose bool   `json:"can_propose"`
	}
	if err := parseJSON(w, r, &input); err != nil {
		return err
	}
	if input.Entity <= 0 || input.Outlet <= 0 || !providerRandom(input.RequestID) {
		return badInput
	}
	request, ok := g.browserRequest(r)
	if !ok || input.RequestID != request.ID {
		return problem{http.StatusConflict, "Esta solicitud venció o fue reemplazada. Volvé al asistente e iniciá una conexión nueva."}
	}
	tx, err := g.app.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	m, err := scopedMembership(tx, u.id, input.Entity, mcpReadCapability)
	if err != nil {
		return err
	}
	if err = requireSelectedDocumentOutlet(tx, m, input.Outlet); err != nil {
		return err
	}
	if input.CanPropose && (!request.ProposalsAllowed || !g.app.remoteProposalsAvailable(m)) {
		return forbiddenRole
	}
	now := g.app.tokenTime()
	grant := remoteGrant{
		client: request.Client, callback: request.Callback, challenge: request.Challenge, state: request.State,
		actor: u.id, entity: input.Entity, outlet: input.Outlet, passwordDigest: sha256.Sum256([]byte(u.password)),
		expires:    now.Add(remoteCodeLifetime),
		canPropose: input.CanPropose,
	}
	code := newProviderRandom()
	g.mu.Lock()
	for id, pending := range g.grants {
		if !pending.expires.After(now) {
			delete(g.grants, id)
		}
	}
	if len(g.grants) >= 1024 {
		g.mu.Unlock()
		return problem{429, "Hay demasiadas conexiones en curso. Probá de nuevo."}
	}
	g.grants[code] = grant
	g.mu.Unlock()

	setRemoteCookie(w, "", -1)
	redirect, _ := url.Parse(grant.callback)
	redirect.RawQuery = url.Values{"code": {code}, "state": {grant.state}, "iss": {g.origin}}.Encode()
	jsonResponse(w, 200, map[string]string{"redirect": redirect.String()})
	return nil
}

func remoteOAuthError(w http.ResponseWriter, status int, code string) {
	jsonResponse(w, status, map[string]string{"error": code})
}

func (g *remoteMCP) exchange(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err != nil || t != "application/x-www-form-urlencoded" || r.URL.RawQuery != "" || r.ParseForm() != nil ||
		!singleOAuthValues(r.PostForm) || !g.validResource(r.PostForm.Get("resource")) {
		remoteOAuthError(w, 400, "invalid_request")
		return
	}
	form := r.PostForm
	switch form.Get("grant_type") {
	case "refresh_token":
		g.refresh(w, r)
		return
	case "authorization_code":
	default:
		remoteOAuthError(w, 400, "unsupported_grant_type")
		return
	}
	verifier := form.Get("code_verifier")
	if len(verifier) < 43 || len(verifier) > 128 || strings.ContainsFunc(verifier, func(c rune) bool {
		return !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~", c)
	}) {
		remoteOAuthError(w, 400, "invalid_grant")
		return
	}
	hash := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(hash[:])
	code := form.Get("code")
	g.mu.Lock()
	grant, found := g.grants[code]
	var rejection string
	switch {
	case !found:
		rejection = "unknown or already used code"
	case grant.client != form.Get("client_id"):
		rejection = "client mismatch"
	case grant.callback != form.Get("redirect_uri"):
		rejection = "redirect URI mismatch"
	case subtle.ConstantTimeCompare([]byte(grant.challenge), []byte(challenge)) != 1:
		rejection = "PKCE mismatch"
	case !grant.expires.After(g.app.tokenTime()):
		rejection = "expired code"
	default:
		delete(g.grants, code)
	}
	g.mu.Unlock()
	if rejection != "" {
		if grant.client == antigravityClientID {
			log.Printf("Antigravity MCP authorization code rejected: %s", rejection)
		}
		if rejection == "expired code" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{
				"error": "invalid_grant", "error_description": "The authorization code expired. Start a new connection.",
			})
		} else {
			remoteOAuthError(w, http.StatusBadRequest, "invalid_grant")
		}
		return
	}

	u := user{id: grant.actor}
	err = g.app.db.QueryRowContext(r.Context(), `SELECT password FROM users WHERE id=$1 AND active=TRUE`, u.id).Scan(&u.password)
	digest := sha256.Sum256([]byte(u.password))
	if errors.Is(err, sql.ErrNoRows) || err == nil && (!mcpAccountAllowed(g.app.requestAuthPolicy(r).Context(), u.password) || digest != grant.passwordDigest) {
		remoteOAuthError(w, 400, "invalid_grant")
		return
	}
	if err != nil {
		remoteOAuthError(w, 500, "server_error")
		return
	}

	token, refresh := newProviderRandom(), newProviderRandom()
	renewal := remoteReadRenewal{client: grant.client, hash: sha256.Sum256([]byte(refresh)), canPropose: grant.canPropose}
	if _, err = g.app.createReadCredentialWithRenewal(r.Context(), u, grant.entity, &grant.outlet, remoteInternalToken(token), &renewal); err != nil {
		var issue problem
		if errors.As(err, &issue) {
			remoteOAuthError(w, 400, "invalid_grant")
		} else {
			remoteOAuthError(w, 500, "server_error")
		}
		return
	}
	writeRemoteTokens(w, token, refresh, grant.canPropose)
}

// The remote token namespace and the internal request marker separate hosted access from manual keys.
func remoteInternalToken(token string) string {
	sum := remoteAccessHash(token)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type remoteReadContextKey struct{}

func (g *remoteMCP) serveMCP(w http.ResponseWriter, r *http.Request, api http.Handler) {
	w.Header().Set("Cache-Control", "no-store")
	if origins := r.Header.Values("Origin"); len(origins) > 0 && (len(origins) != 1 || origins[0] != g.origin) {
		http.Error(w, "Forbidden origin", http.StatusForbidden)
		return
	}
	challenge := func() {
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+g.origin+remoteResourceMetadata+`", scope="`+strings.Join(g.supportedScopes(), " ")+`"`)
		failure(w, unauthenticated)
	}
	bearer, hasBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(r.Header.Values("Authorization")) != 1 || !hasBearer || !providerRandom(bearer) {
		challenge()
		return
	}

	// Validate the current grant again for each request and for every tool read.
	// The internal client dispatches only the fixed read routes, without cookies.
	token := remoteInternalToken(bearer)
	client, err := mcpclient.NewLocal(g.origin, token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.ServeHTTP(w, g.app.requestAuthPolicy(r.WithContext(context.WithValue(r.Context(), remoteReadContextKey{}, true))))
	}))
	if err != nil {
		failure(w, err)
		return
	}
	if _, err = client.Me(r.Context()); err != nil {
		challenge()
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	server := gomarmcp.NewReadServer(client)
	if err := g.addRemoteProposalTools(r.Context(), bearer, client, server); err != nil {
		failure(w, err)
		return
	}
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 64 << 10,
	})
	handler.ServeHTTP(w, r)
}
