package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

type recordUUIDPath struct {
	name    string
	parent  string
	query   string
	missing error
}

// Resolve only application record IDs. A sale request key, a reservation
// reference, an invite, or a provider ID keeps its existing request format.
var scopedRecordUUIDPaths = []recordUUIDPath{
	{"supplier", "entity", `SELECT id FROM suppliers WHERE record_id=$1 AND entity_id=$2`, problem{404, "No se encontró el proveedor."}},
	{"document", "entity", `SELECT d.id FROM documents d JOIN outlets o ON o.record_id=d.outlet_record_id
		JOIN outlet_grants g ON g.outlet_record_id=o.record_id
		JOIN memberships m ON m.record_id=g.membership_record_id AND m.entity_record_id=d.entity_record_id
		WHERE d.record_id=$1 AND d.entity_id=$2 AND ($3::bigint IS NULL OR d.outlet_id=$3)
		AND m.user_id=$4 AND m.active AND o.active`, missingDocumentDetail},
	{"product", "outlet", `SELECT p.id FROM pos_products p JOIN outlets o ON o.record_id=p.outlet_record_id
		WHERE p.record_id=$1 AND o.id=$2 AND o.entity_id=$3`, posMissingProduct},
	{"article", "outlet", `SELECT k.legacy_id FROM knowledge_articles k JOIN outlets o ON o.record_id=k.outlet_record_id
		WHERE k.id=$1 AND o.id=$2 AND o.entity_id=$3`, missingKnowledge},
	{"payable", "entity", `SELECT id FROM ap_payables WHERE record_id=$1 AND entity_id=$2
		AND ($3::bigint IS NULL OR outlet_id=$3)`, missingPayable},
	{"payment", "entity", `SELECT id FROM ap_payments WHERE record_id=$1 AND entity_id=$2
		AND ($3::bigint IS NULL OR outlet_id=$3)`, missingPayment},
	{"run", "entity", `SELECT id FROM reconciliation_read_runs WHERE record_id=$1 AND entity_id=$2`, problem{404, "No se encontró la conciliación."}},
	{"source", "run", `SELECT s.id FROM reconciliation_read_sources s JOIN reconciliation_read_runs r ON r.record_id=s.run_record_id
		WHERE s.record_id=$1 AND r.id=$2 AND r.entity_id=$3`, problem{404, "No se encontró el origen."}},
	{"employee", "entity", `SELECT u.id FROM users u JOIN organization_employees emp ON emp.user_record_id=u.record_id
		WHERE u.record_id=$1 AND emp.entity_id=$2`, problem{404, "No se encontró el empleado."}},
}

func resolveScopedRecordUUIDPaths(r *http.Request, q workspaceIDQuerier, actor int64) error {
	ctx := r.Context()
	var entityID int64
	for _, route := range scopedRecordUUIDPaths {
		reference := canonicalRecordUUID(r.PathValue(route.name))
		if reference == "" {
			continue
		}
		if entityID == 0 {
			id, err := pathID(r, "entity")
			if err != nil {
				return missingEntity
			}
			err = q.QueryRowContext(ctx, `SELECT e.id FROM entities e
				JOIN memberships m ON m.entity_record_id=e.record_id
				WHERE e.id=$1 AND m.user_id=$2 AND m.active AND e.active`, id, actor).Scan(&entityID)
			if errors.Is(err, sql.ErrNoRows) {
				return missingEntity
			}
			if err != nil {
				return err
			}
		}
		parent, err := pathID(r, route.parent)
		if err != nil {
			return route.missing
		}
		args := []any{reference, parent}
		switch route.name {
		case "document", "payable", "payment":
			var outlet sql.NullInt64
			if r.PathValue("outlet") != "" {
				id, err := pathID(r, "outlet")
				if err != nil {
					return missingOutlet
				}
				outlet = sql.NullInt64{Int64: id, Valid: true}
			}
			args = append(args, outlet)
			if route.name == "document" {
				args = append(args, actor)
			}
		case "product", "article", "source":
			args = append(args, entityID)
		}
		var legacyID int64
		err = q.QueryRowContext(ctx, route.query, args...).Scan(&legacyID)
		if errors.Is(err, sql.ErrNoRows) {
			return route.missing
		}
		if err != nil {
			return err
		}
		r.SetPathValue(route.name, strconv.FormatInt(legacyID, 10))
	}
	return nil
}
