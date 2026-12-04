package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

const remoteRefreshIdleLifetime = 90 * 24 * time.Hour

type remoteReadRenewal struct {
	client string
	hash   [32]byte
}

var invalidRemoteRefresh = errors.New("invalid hosted MCP renewal")

func remoteAccessHash(token string) [32]byte {
	return sha256.Sum256([]byte("gomar-remote-mcp/v2:" + token))
}

func insertRemoteRefresh(ctx context.Context, tx *sql.Tx, recordID string, hash []byte, expires int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO mcp_remote_refresh_tokens(token_hash, access_record_id, expires_at)
		VALUES($1,$2,$3)`, hash, recordID, expires)
	return err
}

func writeRemoteTokens(w http.ResponseWriter, access, refresh string) {
	jsonResponse(w, http.StatusOK, map[string]any{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer",
		"expires_in": int(mcpTokenLifetime.Seconds()), "scope": remoteMCPScope,
	})
}

func (g *remoteMCP) refresh(w http.ResponseWriter, r *http.Request) {
	client, prior := r.PostForm.Get("client_id"), r.PostForm.Get("refresh_token")
	if remoteClientName(client) == "" || !providerRandom(prior) ||
		(r.PostForm.Get("scope") != "" && r.PostForm.Get("scope") != remoteMCPScope) {
		remoteOAuthError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	access, refresh := newProviderRandom(), newProviderRandom()
	err := g.rotateRefresh(g.app.requestAuthPolicy(r).Context(), client, prior, access, refresh)
	if errors.Is(err, invalidRemoteRefresh) {
		remoteOAuthError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	if err != nil {
		remoteOAuthError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeRemoteTokens(w, access, refresh)
}

func (g *remoteMCP) rotateRefresh(ctx context.Context, client, prior, access, refresh string) error {
	tx, err := g.app.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := g.app.tokenTime()
	priorHash := sha256.Sum256([]byte(prior))
	var recordID, password string
	var passwordDigest []byte
	var userID, entityID, outletID int64
	// Lock the connection first. The next statement reads the latest rotation state after a concurrent refresh.
	err = tx.QueryRowContext(ctx, `SELECT t.record_id,t.user_id,t.entity_id,t.outlet_id,t.password_digest,u.password
		FROM mcp_remote_refresh_tokens rt JOIN mcp_read_tokens t ON t.record_id=rt.access_record_id
		JOIN users u ON u.id=t.user_id AND u.active=TRUE
		WHERE rt.token_hash=$1 AND t.remote_client=$2 AND t.issued_at<=$3 AND t.expires_at>$3 AND rt.expires_at>$3
		FOR UPDATE OF t`, priorHash[:], client, now.Unix()).
		Scan(&recordID, &userID, &entityID, &outletID, &passwordDigest, &password)
	if errors.Is(err, sql.ErrNoRows) {
		return invalidRemoteRefresh
	}
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(password))
	if !mcpAccountAllowed(ctx, password) || subtle.ConstantTimeCompare(passwordDigest, digest[:]) != 1 {
		return invalidRemoteRefresh
	}

	var used bool
	err = tx.QueryRowContext(ctx, `SELECT used FROM mcp_remote_refresh_tokens WHERE token_hash=$1`, priorHash[:]).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		return invalidRemoteRefresh
	}
	if err != nil {
		return err
	}
	if used {
		if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_read_tokens WHERE record_id=$1`, recordID); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return invalidRemoteRefresh
	}

	membership, err := scopedMembership(tx, userID, entityID, mcpReadCapability)
	if err == nil {
		err = requireSelectedDocumentOutlet(tx, membership, outletID)
	}
	if err != nil {
		var denied problem
		if errors.As(err, &denied) {
			return invalidRemoteRefresh
		}
		return err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE mcp_remote_refresh_tokens SET used=TRUE WHERE token_hash=$1`, priorHash[:]); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_remote_refresh_tokens WHERE access_record_id=$1 AND expires_at<=$2`, recordID, now.Unix()); err != nil {
		return err
	}
	nextHash := sha256.Sum256([]byte(refresh))
	expires := now.Add(remoteRefreshIdleLifetime).Unix()
	if err := insertRemoteRefresh(ctx, tx, recordID, nextHash[:], expires); err != nil {
		return err
	}
	encodedAccess := remoteAccessHash(access)
	accessHash := sha256.Sum256(encodedAccess[:])
	if _, err := tx.ExecContext(ctx, `UPDATE mcp_read_tokens SET token_hash=$1,remote_access_expires_at=$2,expires_at=$3
		WHERE record_id=$4`, accessHash[:], now.Add(mcpTokenLifetime).Unix(), expires, recordID); err != nil {
		return err
	}
	return tx.Commit()
}
