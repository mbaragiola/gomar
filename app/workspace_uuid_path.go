package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

type workspaceIDQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Resolve UUID workspace links only for the current principal. The existing
// handlers still check the live role, branch grants and any hosted entitlement.
func resolveWorkspaceUUIDPath(r *http.Request, q workspaceIDQuerier, actor int64) error {
	ctx := r.Context()
	if reference := canonicalRecordUUID(r.PathValue("entity")); reference != "" {
		var id int64
		err := q.QueryRowContext(ctx, `SELECT e.id FROM entities e
			JOIN memberships m ON m.entity_record_id=e.record_id
			WHERE e.record_id=$1 AND m.user_id=$2 AND m.active AND e.active`, reference, actor).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return missingEntity
		}
		if err != nil {
			return err
		}
		r.SetPathValue("entity", strconv.FormatInt(id, 10))
	}
	if reference := canonicalRecordUUID(r.PathValue("outlet")); reference != "" {
		entity, err := pathID(r, "entity")
		if err != nil {
			return missingEntity
		}
		var id int64
		err = q.QueryRowContext(ctx, `SELECT o.id FROM outlets o
			JOIN outlet_grants g ON g.outlet_record_id=o.record_id
			JOIN memberships m ON m.record_id=g.membership_record_id AND m.entity_record_id=o.entity_record_id
			WHERE o.record_id=$1 AND o.entity_id=$2 AND m.user_id=$3 AND m.active`, reference, entity, actor).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return missingOutlet
		}
		if err != nil {
			return err
		}
		r.SetPathValue("outlet", strconv.FormatInt(id, 10))
	}
	return resolveScopedRecordUUIDPaths(r, q, actor)
}
