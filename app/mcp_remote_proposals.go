package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"slices"

	"github.com/mbaragiola/gomar/app/internal/gomarmcp"
	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (a *app) remoteProposalsAvailable(m entityMembership) bool {
	return a.enableMCPDocumentProposals && slices.Contains(capabilities[m.role], draftCapability) ||
		a.stockReceiptProposalsEnabled() && hasStockReceiptRole(m.role)
}

func (g *remoteMCP) addRemoteProposalTools(ctx context.Context, bearer string, client *mcpclient.Client, server *mcp.Server) error {
	if !g.app.enableMCPDocumentProposals && !g.app.stockReceiptProposalsEnabled() {
		return nil
	}
	raw := remoteAccessHash(bearer)
	hash := sha256.Sum256(raw[:])
	var role string
	err := g.app.db.QueryRowContext(ctx, `SELECT m.role FROM mcp_read_tokens t JOIN memberships m
		ON m.user_id=t.user_id AND m.entity_id=t.entity_id AND m.active
		WHERE t.token_hash=$1 AND t.remote_access_can_propose AND t.remote_access_expires_at>$2 AND t.expires_at>$2`,
		hash[:], g.app.tokenTime().Unix()).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	proposals := mcpclient.NewLocalProposalClient(client)
	if g.app.enableMCPDocumentProposals && slices.Contains(capabilities[role], draftCapability) {
		gomarmcp.AddDocumentProposalTool(server, proposals)
	}
	if g.app.stockReceiptProposalsEnabled() && hasStockReceiptRole(role) {
		gomarmcp.AddStockReceiptProposalTool(server, proposals)
	}
	return nil
}

// The hosted bearer only reaches this path through the in-process MCP transport.
// Keep the original proposal review and audit rows, linking their credential
// handle to the revocable hosted connection. No proposal key is sent to a client.
func (a *app) loadRemoteProposalKey(ctx context.Context, tx *sql.Tx, hash []byte, scope *wikiProposalScope, purpose string) (int64, int64, error) {
	if purpose != stockReceiptKeyPurpose && purpose != documentKeyPurpose {
		return 0, 0, unauthenticated
	}
	now := a.tokenTime()
	var actor int64
	err := tx.QueryRowContext(ctx, `SELECT user_id FROM mcp_read_tokens WHERE token_hash=$1
		AND remote_access_can_propose AND remote_access_expires_at>$2 AND expires_at>$2`, hash, now.Unix()).Scan(&actor)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, unauthenticated
	}
	if err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND active FOR NO KEY UPDATE`, actor).Scan(&actor); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, 0, unauthenticated
		}
		return 0, 0, err
	}
	var recordID string
	var password []byte
	var entity, outlet int64
	now = a.tokenTime()
	err = tx.QueryRowContext(ctx, `SELECT record_id,entity_id,outlet_id,password_digest FROM mcp_read_tokens
		WHERE token_hash=$1 AND user_id=$2 AND remote_access_can_propose AND remote_access_expires_at>$3 AND expires_at>$3
		FOR SHARE`, hash, actor, now.Unix()).Scan(&recordID, &entity, &outlet, &password)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, unauthenticated
	}
	if err != nil {
		return 0, 0, err
	}
	if _, err := loadMCPToken(ctx, tx, hash, now); err != nil {
		return 0, 0, err
	}
	if entity != scope.entity {
		return 0, 0, missingEntity
	}
	if outlet != scope.outlet {
		return 0, 0, missingOutlet
	}
	scope.actor = actor
	expiry := now.Add(wikiProposalLifetime).Unix()
	keyHash := sha256.Sum256([]byte(newProviderRandom()))
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO mcp_wiki_proposal_tokens
		(actor_id,entity_id,outlet_id,token_hash,password_digest,issued_at,expires_at,purpose,record_id,remote_access_record_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (remote_access_record_id,purpose) DO UPDATE SET issued_at=EXCLUDED.issued_at,expires_at=EXCLUDED.expires_at
		WHERE mcp_wiki_proposal_tokens.revoked_at IS NULL RETURNING id`,
		actor, entity, outlet, keyHash[:], password, now.Unix(), expiry, purpose, newRecordUUIDv7(now), recordID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, unauthenticated
	}
	return id, expiry, err
}
