package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type proposalSummary struct {
	ID      int64  `json:"id"`
	Status  string `json:"status"`
	Expires string `json:"expires_at"`
}

type proposalGroups map[string][]proposalSummary

// Only the issuing login can review a proposal. Pin current membership and
// grant once, without taking the native write locks used during decisions.
// Include revoked and expired sessions until their proposals age out.
func (a *app) listProposalSummaries(ctx context.Context, tx *sql.Tx, s wikiProposalScope, login []byte) (proposalGroups, hostedPOSBarcodeLease, error) {
	var lease hostedPOSBarcodeLease
	now := a.tokenTime()
	cutoff := now.Add(-wikiProposalRetention).Unix()
	rows, err := tx.QueryContext(ctx, `SELECT m.role,sa.action
		FROM mcp_proposal_sessions k
		JOIN mcp_proposal_session_actions sa ON sa.session_id=k.id
		JOIN entities e ON e.id=k.entity_id AND e.active
		JOIN memberships m ON m.entity_id=e.id AND m.user_id=k.actor_id AND m.active
		JOIN outlets o ON o.entity_id=e.id AND o.id=k.outlet_id AND o.active
		JOIN outlet_grants g ON g.membership_id=m.id AND g.outlet_id=o.id
		WHERE k.actor_id=$1 AND k.entity_id=$2 AND k.outlet_id=$3 AND k.login_hash=$4 AND k.expires_at>$5
		ORDER BY sa.action FOR SHARE OF e,m,o,g`, s.actor, s.entity, s.outlet, login, cutoff)
	if err != nil {
		return nil, lease, err
	}
	defer rows.Close()
	var role string
	var actions []string
	for rows.Next() {
		var action string
		if err = rows.Scan(&role, &action); err != nil {
			return nil, lease, err
		}
		actions = append(actions, action)
	}
	if err = rows.Err(); err != nil {
		return nil, lease, err
	}
	result := proposalGroups{}
	if len(actions) == 0 {
		return result, lease, nil
	}

	sources := a.proposalSources(role)
	args := []any{s.actor, s.entity, s.outlet, now.Unix(), login, cutoff}
	var queries []string
	for _, action := range slices.Compact(actions) {
		source := sources[action]
		if !source.enabled || !source.allowed {
			continue
		}
		if action == posBarcodeSessionAction {
			lease, err = a.lockHostedPOSBarcode(ctx, tx, posRenameScopeFrom(s))
			if errors.Is(err, missingOutlet) {
				continue
			}
			if err != nil {
				return nil, lease, err
			}
		}
		args = append(args, action)
		param := fmt.Sprintf("$%d", len(args))
		filter := ""
		if source.table == "mcp_pos_catalog_proposals" || source.table == "mcp_stock_adjustment_proposals" {
			filter = " AND p.action=" + param
		}
		// Keep the pending-first limit per action, even for shared tables.
		queries = append(queries, `(SELECT `+param+`::text AS kind,p.id,
		CASE WHEN p.status='pending' AND p.expires_at<=$4 THEN 'expired'
		WHEN p.status='pending' AND t.revoked_at IS NOT NULL THEN 'revoked'
		ELSE p.status END AS state,p.expires_at,p.created_at
		FROM `+source.table+` p JOIN mcp_proposal_sessions t ON t.record_id=p.session_record_id
		WHERE p.actor_id=$1 AND p.entity_id=$2 AND p.outlet_id=$3 AND t.login_hash=$5 AND p.expires_at>$6`+filter+`
		ORDER BY (p.status='pending' AND p.expires_at>$4 AND t.revoked_at IS NULL) DESC,p.created_at DESC,p.id DESC LIMIT 30)`)
	}
	if len(queries) == 0 {
		return result, lease, nil
	}
	summaries, err := tx.QueryContext(ctx, `SELECT kind,id,state,expires_at FROM (`+strings.Join(queries, " UNION ALL ")+`) AS summaries
		ORDER BY kind,(state='pending') DESC,created_at DESC,id DESC`, args...)
	if err != nil {
		return nil, lease, err
	}
	defer summaries.Close()
	for summaries.Next() {
		var action string
		var item proposalSummary
		var expiry int64
		if err = summaries.Scan(&action, &item.ID, &item.Status, &expiry); err != nil {
			return nil, lease, err
		}
		item.Expires = time.Unix(expiry, 0).UTC().Format(time.RFC3339)
		result[action] = append(result[action], item)
	}
	return result, lease, summaries.Err()
}
