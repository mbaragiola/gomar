package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const mcpReadCapability = "read_business_data"
const mcpTokenLifetime = 15 * time.Minute

type mcpTokenScope struct {
	entityMembership
	outlet   sql.NullInt64
	username string
}

type mcpPlace struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	UUID string `json:"uuid,omitempty"`
}

type mcpSalesOutlet struct {
	mcpPlace
	SaleCount  int64 `json:"sale_count"`
	TotalMinor int64 `json:"total_minor"`
}

type mcpSales struct {
	Period     string           `json:"period"`
	Timezone   string           `json:"timezone"`
	From       string           `json:"from"`
	To         string           `json:"to"`
	Currency   string           `json:"currency"`
	SaleCount  int64            `json:"sale_count"`
	TotalMinor int64            `json:"total_minor"`
	Outlets    []mcpSalesOutlet `json:"outlets"`
}

func (a *app) tokenTime() time.Time {
	if a.mcpClock != nil {
		return a.mcpClock()
	}
	return time.Now()
}

func (a *app) registerMCP(add func(string, string, http.HandlerFunc)) {
	if !a.enableMCP {
		return
	}
	add("/api/v1/auth/mcp-token", http.MethodPost, a.protected(a.issueMCPToken))
	add("/api/v1/auth/mcp-token/{token}", http.MethodDelete, a.protected(a.revokeMCPToken))
	add("/api/v1/entities/{entity}/outlets/{outlet}/mcp-read-access", http.MethodGet, a.protectedWithCache(a.listOwnMCPReadAccess, true))
	add("/api/v1/mcp/me", http.MethodGet, a.mcpRead(mcpMe))
	add("/api/v1/mcp/entities", http.MethodGet, a.mcpRead(a.mcpDiscoveryEntities))
	add("/api/v1/mcp/entities/{entity}/outlets", http.MethodGet, a.mcpRead(a.mcpDiscoveryOutlets))
	if a.enablePOS {
		add("/api/v1/mcp/entities/{entity}/sales-summary", http.MethodGet, a.mcpRead(a.mcpSalesSummary))
		add(mcpWorkspaceBase+"/pos-sale-times/{request}", http.MethodGet, a.mcpRead(a.mcpPOSSaleTime))
		add(mcpWorkspaceBase+"/pos-receipts/{request}", http.MethodGet, a.mcpRead(a.mcpPOSReceiptHandoff))
		if a.enablePOSTableChecks {
			add(mcpWorkspaceBase+"/pos-table-checks/{table}", http.MethodGet, a.mcpRead(a.mcpPOSTableCheck))
		}
	}
	a.registerMCPWorkspace(add)
	a.registerMCPAccountingReads(add)
	a.registerMCPBookingReads(add)
	a.registerMCPDetailReads(add)
	a.registerMCPFinanceStockReads(add)
	add(mcpWorkspaceBase+"/sales-export-handoff", http.MethodGet, a.mcpRead(a.mcpTenantSalesExportHandoff))
	a.registerMCPReservationQueue(add)
}

func (a *app) issueMCPToken(w http.ResponseWriter, r *http.Request, u user) error {
	w.Header().Set("Cache-Control", "no-store")
	if u.employee {
		return forbiddenRole
	}
	var input struct {
		Entity int64  `json:"entity_id"`
		Outlet *int64 `json:"outlet_id"`
	}
	body, err := readJSONBody(w, r)
	if err != nil {
		return err
	}
	if err := decodePayables(body, &input, "entity_id", "outlet_id"); err != nil {
		return err
	}
	if input.Entity <= 0 || input.Outlet != nil && *input.Outlet <= 0 {
		return badInput
	}
	result, err := a.createReadCredential(r.Context(), u, input.Entity, input.Outlet, newProviderRandom())
	if err != nil {
		return err
	}
	setMCPReadServerTime(w, a.tokenTime())
	jsonResponse(w, http.StatusCreated, result)
	return nil
}

type readCredential struct {
	ID        int64  `json:"id"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

func (a *app) createReadCredential(ctx context.Context, u user, entity int64, outlet *int64, token string) (readCredential, error) {
	return a.createReadCredentialWithRenewal(ctx, u, entity, outlet, token, nil)
}

func (a *app) createReadCredentialWithRenewal(ctx context.Context, u user, entity int64, outlet *int64, token string, renewal *remoteReadRenewal) (readCredential, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return readCredential{}, err
	}
	defer tx.Rollback()
	m, err := scopedMembership(tx, u.id, entity, mcpReadCapability)
	if err != nil {
		return readCredential{}, err
	}
	if err := lockPostgresEntity(ctx, tx, m.ID); errors.Is(err, sql.ErrNoRows) {
		return readCredential{}, missingEntity
	} else if err != nil {
		return readCredential{}, err
	}
	m, err = scopedMembership(tx, u.id, entity, mcpReadCapability)
	if err != nil {
		return readCredential{}, err
	}
	if outlet != nil {
		if err := requireSelectedDocumentOutlet(tx, m, *outlet); err != nil {
			return readCredential{}, err
		}
	}
	now := a.tokenTime()
	if err := requireMCPReadKeyCapacity(ctx, tx, m.ID, u.id, now.Unix()); err != nil {
		return readCredential{}, err
	}
	expiry := now.Add(mcpTokenLifetime)
	var accessExpiry, client any
	canPropose := false
	if renewal != nil {
		accessExpiry, client = expiry.Unix(), renewal.client
		expiry = now.Add(remoteRefreshIdleLifetime)
		canPropose = renewal.canPropose
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return readCredential{}, err
	}
	sum := sha256.Sum256(raw)
	password := sha256.Sum256([]byte(u.password))
	var id int64
	recordID := newRecordUUIDv7(now)
	if err := tx.QueryRowContext(ctx, `INSERT INTO mcp_read_tokens(user_id,entity_id,outlet_id,token_hash,password_digest,issued_at,expires_at,record_id,
		remote_access_expires_at,remote_client,remote_can_propose,remote_access_can_propose)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$11) RETURNING id`,
		u.id, entity, outlet, sum[:], password[:], now.Unix(), expiry.Unix(), recordID, accessExpiry, client, canPropose).Scan(&id); err != nil {
		return readCredential{}, err
	}
	if renewal != nil {
		if err := insertRemoteRefresh(ctx, tx, recordID, renewal.hash[:], expiry.Unix()); err != nil {
			return readCredential{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return readCredential{}, err
	}
	return readCredential{ID: id, Token: token, ExpiresAt: expiry.UTC().Format(time.RFC3339)}, nil
}

func (a *app) revokeMCPToken(w http.ResponseWriter, r *http.Request, u user) error {
	w.Header().Set("Cache-Control", "no-store")
	id, err := pathID(r, "token")
	if err != nil || id <= 0 {
		return badInput
	}
	if _, err := a.db.ExecContext(r.Context(), `DELETE FROM mcp_read_tokens WHERE id=$1 AND user_id=$2`, id, u.id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func parseReadBearer(r *http.Request) ([]byte, error) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return nil, unauthenticated
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) != 43 {
		return nil, unauthenticated
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 {
		return nil, unauthenticated
	}
	sum := sha256.Sum256(raw)
	return sum[:], nil
}

func loadMCPToken(ctx context.Context, tx *sql.Tx, hash []byte, now time.Time) (mcpTokenScope, error) {
	s := mcpTokenScope{}
	var entityID, userID int64
	var digest []byte
	var password string
	err := tx.QueryRowContext(ctx, `SELECT t.user_id,t.entity_id,t.outlet_id,t.password_digest,u.username,u.password
		FROM mcp_read_tokens t JOIN users u ON u.id=t.user_id AND u.active=TRUE
		WHERE t.token_hash=$1 AND t.issued_at<=$2 AND t.expires_at>$2
			AND ((t.remote_client IS NULL AND NOT $3::boolean) OR (t.remote_access_expires_at>$2 AND $3::boolean))`,
		hash, now.Unix(), ctx.Value(remoteReadContextKey{}) == true).
		Scan(&userID, &entityID, &s.outlet, &digest, &s.username, &password)
	if errors.Is(err, sql.ErrNoRows) {
		return s, unauthenticated
	}
	if err != nil {
		return s, err
	}
	check := sha256.Sum256([]byte(password))
	if !mcpAccountAllowed(ctx, password) || subtle.ConstantTimeCompare(check[:], digest) != 1 {
		return s, unauthenticated
	}
	s.entityMembership, err = scopedMembership(tx, userID, entityID, mcpReadCapability)
	if err != nil {
		return s, err
	}
	if s.outlet.Valid {
		err = requireSelectedDocumentOutlet(tx, s.entityMembership, s.outlet.Int64)
	}
	return s, err
}

type mcpReadHandler func(*http.Request, *sql.Tx, mcpTokenScope) (any, error)

func (a *app) mcpRead(next mcpReadHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		hash, err := parseReadBearer(r)
		if err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			failure(w, err)
			return
		}
		tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			failure(w, err)
			return
		}
		defer tx.Rollback()
		s, err := loadMCPToken(r.Context(), tx, hash, a.tokenTime())
		if err != nil {
			failure(w, err)
			return
		}
		if err := resolveWorkspaceUUIDPath(r, tx, s.userID); err != nil {
			failure(w, err)
			return
		}
		if entity := r.PathValue("entity"); entity != "" {
			id, e := pathID(r, "entity")
			if e != nil || id != s.ID {
				failure(w, missingEntity)
				return
			}
		}
		result, err := next(r, tx, s)
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			failure(w, err)
			return
		}
		jsonResponse(w, http.StatusOK, result)
	}
}

func mcpMe(r *http.Request, _ *sql.Tx, s mcpTokenScope) (any, error) {
	if r.URL.RawQuery != "" {
		return nil, badInput
	}
	return map[string]any{"id": s.userID, "username": s.username}, nil
}

func mcpEntities(r *http.Request, _ *sql.Tx, s mcpTokenScope) (any, error) {
	if r.URL.RawQuery != "" {
		return nil, badInput
	}
	return map[string]any{"entities": []mcpPlace{{ID: s.ID, Name: s.Name, UUID: s.UUID}}}, nil
}

func mcpOutlets(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	if r.URL.RawQuery != "" {
		return nil, badInput
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT o.id,o.name,o.record_id FROM outlets o JOIN outlet_grants g ON g.outlet_record_id=o.record_id
		WHERE g.membership_id=$1 AND o.entity_id=$2 AND o.active=TRUE AND ($3::bigint IS NULL OR o.id=$3)
		ORDER BY o.id`, s.id, s.ID, s.outlet)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []mcpPlace{}
	for rows.Next() {
		var v mcpPlace
		if err := rows.Scan(&v.ID, &v.Name, &v.UUID); err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	return map[string]any{"outlets": values}, rows.Err()
}

func mcpMonth(now time.Time, period string) (time.Time, time.Time, error) {
	local := now.In(payablesLocation)
	from := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, payablesLocation)
	switch period {
	case "this_month":
	case "previous_month":
		from = from.AddDate(0, -1, 0)
	default:
		return time.Time{}, time.Time{}, badInput
	}
	return from, from.AddDate(0, 1, 0), nil
}

// Only the opt-in fixture uses this aggregate. Derive the exact outlets
// and sum their accounted receipts in one repeatable-read statement. A
// self-hosted root with no grants has a null-outlet sentinel; an admitted
// active outlet with no receipts remains a real zero-valued row.
const hostedMonthlySalesSQL = `
WITH discovery_input(actor_id,entity_id,outlet_id,checked_at,native_entity_list) AS (
    VALUES ($1::bigint,$2::bigint,$3::bigint,COALESCE($6::timestamptz,statement_timestamp()),FALSE)
), ` + hostedScopeEligibilitySQL + `
SELECT d.outlet_id,d.name,COUNT(p.id),COALESCE(SUM(p.total_minor),0)::bigint
FROM discovery_admitted d
LEFT JOIN gomar.pos_sales p ON p.outlet_id=d.outlet_id AND p.recorded_at >= $4 AND p.recorded_at < $5
GROUP BY d.outlet_id,d.name ORDER BY d.outlet_id`

func (a *app) mcpSalesSummary(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["period"]) != 1 {
		return nil, badInput
	}
	for key, values := range q {
		if key != "period" && key != "outlet_id" || len(values) != 1 {
			return nil, badInput
		}
	}
	outlet := s.outlet
	if requested := q["outlet_id"]; len(requested) == 1 {
		id, err := strconv.ParseInt(requested[0], 10, 64)
		if err != nil || id <= 0 {
			return nil, badInput
		}
		if outlet.Valid && id != outlet.Int64 {
			return nil, missingOutlet
		}
		if err := requireSelectedDocumentOutlet(tx, s.entityMembership, id); err != nil {
			return nil, err
		}
		outlet = sql.NullInt64{Int64: id, Valid: true}
	}
	period := q.Get("period")
	from, to, err := mcpMonth(a.tokenTime(), period)
	if err != nil {
		return nil, err
	}
	// The stored UTC string can end immediately in Z or have fractional
	// seconds. Whole-second prefixes keep both forms on the correct side.
	const prefix = "2006-01-02T15:04:05"
	query := `SELECT o.id,o.name,count(p.id),COALESCE(sum(p.total_minor),0)::bigint
		FROM outlets o JOIN outlet_grants g ON g.outlet_id=o.id
		LEFT JOIN pos_sales p ON p.outlet_id=o.id AND p.recorded_at >= $4 AND p.recorded_at < $5
		WHERE g.membership_id=$1 AND o.entity_id=$2 AND o.active=TRUE AND ($3::bigint IS NULL OR o.id=$3)
		GROUP BY o.id,o.name ORDER BY o.id`
	args := []any{s.id, s.ID, outlet, from.UTC().Format(prefix), to.UTC().Format(prefix)}
	hosted := a.hostedDiscoveryRead
	if hosted != nil {
		query = hostedMonthlySalesSQL
		args[0] = s.userID
		var clock sql.NullTime
		if hosted.now != nil {
			clock = sql.NullTime{Time: hosted.clock(), Valid: true}
		}
		args = append(args, clock)
	}
	rows, err := tx.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := mcpSales{Period: period, Timezone: payablesLocation.String(), From: from.Format(time.RFC3339), To: to.Format(time.RFC3339), Currency: "ARS", Outlets: []mcpSalesOutlet{}}
	found := false
	for rows.Next() {
		var row mcpSalesOutlet
		var id sql.NullInt64
		if err := rows.Scan(&id, &row.Name, &row.SaleCount, &row.TotalMinor); err != nil {
			return nil, err
		}
		found = true
		if !id.Valid { // Explicit self-host root, no active grants.
			continue
		}
		row.ID = id.Int64
		if res.SaleCount > (1<<63)-1-row.SaleCount || res.TotalMinor > (1<<63)-1-row.TotalMinor {
			return nil, errors.New("sales summary exceeds signed 64-bit range")
		}
		res.SaleCount += row.SaleCount
		res.TotalMinor += row.TotalMinor
		res.Outlets = append(res.Outlets, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if hosted != nil && !found {
		if outlet.Valid {
			return nil, missingOutlet
		}
		return nil, missingEntity
	}
	return res, nil
}
