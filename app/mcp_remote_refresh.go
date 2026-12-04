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
	client     string
	hash       [32]byte
	canPropose bool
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

func writeRemoteTokens(w http.ResponseWriter, access, refresh string, canPropose bool) {
	scope := remoteMCPScope
	if canPropose {
		scope += " " + remoteMCPProposalScope
	}
	jsonResponse(w, http.StatusOK, map[string]any{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer",
		"expires_in": int(mcpTokenLifetime.Seconds()), "scope": scope,
	})
}

func (g *remoteMCP) refresh(w http.ResponseWriter, r *http.Request) {
	client, prior := r.PostForm.Get("client_id"), r.PostForm.Get("refresh_token")
	requested := r.PostForm.Get("scope")
	valid, proposes := remoteScope(requested)
	if remoteClientName(client) == "" || !providerRandom(prior) || !valid {
		remoteOAuthError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	access, refresh := newProviderRandom(), newProviderRandom()
	canPropose, err := g.rotateRefresh(g.app.requestAuthPolicy(r).Context(), client, prior, access, refresh, requested, proposes)
	if errors.Is(err, invalidRemoteRefresh) {
		remoteOAuthError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	if err != nil {
		remoteOAuthError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeRemoteTokens(w, access, refresh, canPropose)
}

func (g *remoteMCP) rotateRefresh(ctx context.Context, client, prior, access, refresh, scope string, proposes bool) (bool, error) {
	tx, err := g.app.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	now := g.app.tokenTime()
	priorHash := sha256.Sum256([]byte(prior))
	var recordID, password string
	var passwordDigest []byte
	var proposalGrant bool
	var userID, entityID, outletID int64
	// Lock the connection first. The next statement reads the latest rotation state after a concurrent refresh.
	err = tx.QueryRowContext(ctx, `SELECT t.record_id,t.user_id,t.entity_id,t.outlet_id,t.password_digest,u.password,t.remote_can_propose
		FROM mcp_remote_refresh_tokens rt JOIN mcp_read_tokens t ON t.record_id=rt.access_record_id
		JOIN users u ON u.id=t.user_id AND u.active=TRUE
		WHERE rt.token_hash=$1 AND t.remote_client=$2 AND t.issued_at<=$3 AND t.expires_at>$3 AND rt.expires_at>$3
		FOR UPDATE OF t`, priorHash[:], client, now.Unix()).
		Scan(&recordID, &userID, &entityID, &outletID, &passwordDigest, &password, &proposalGrant)
	if errors.Is(err, sql.ErrNoRows) {
		return false, invalidRemoteRefresh
	}
	if err != nil {
		return false, err
	}
	digest := sha256.Sum256([]byte(password))
	if !mcpAccountAllowed(ctx, password) || subtle.ConstantTimeCompare(passwordDigest, digest[:]) != 1 {
		return false, invalidRemoteRefresh
	}

	var used bool
	err = tx.QueryRowContext(ctx, `SELECT used FROM mcp_remote_refresh_tokens WHERE token_hash=$1`, priorHash[:]).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		return false, invalidRemoteRefresh
	}
	if err != nil {
		return false, err
	}
	if used {
		if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_read_tokens WHERE record_id=$1`, recordID); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, invalidRemoteRefresh
	}

	if proposes && !proposalGrant {
		return false, invalidRemoteRefresh
	}
	canPropose := proposalGrant && (scope == "" || proposes)

	membership, err := scopedMembership(tx, userID, entityID, mcpReadCapability)
	if err == nil {
		err = requireSelectedDocumentOutlet(tx, membership, outletID)
	}
	if err != nil {
		var denied problem
		if errors.As(err, &denied) {
			return false, invalidRemoteRefresh
		}
		return false, err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE mcp_remote_refresh_tokens SET used=TRUE WHERE token_hash=$1`, priorHash[:]); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_remote_refresh_tokens WHERE access_record_id=$1 AND expires_at<=$2`, recordID, now.Unix()); err != nil {
		return false, err
	}
	nextHash := sha256.Sum256([]byte(refresh))
	expires := now.Add(remoteRefreshIdleLifetime).Unix()
	if err := insertRemoteRefresh(ctx, tx, recordID, nextHash[:], expires); err != nil {
		return false, err
	}
	encodedAccess := remoteAccessHash(access)
	accessHash := sha256.Sum256(encodedAccess[:])
	if _, err := tx.ExecContext(ctx, `UPDATE mcp_read_tokens SET token_hash=$1,remote_access_expires_at=$2,expires_at=$3,remote_access_can_propose=$4
		WHERE record_id=$5`, accessHash[:], now.Add(mcpTokenLifetime).Unix(), expires, canPropose, recordID); err != nil {
		return false, err
	}
	return canPropose, tx.Commit()
}
