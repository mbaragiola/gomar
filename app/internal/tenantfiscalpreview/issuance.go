package tenantfiscalpreview

import (
	"context"
	"database/sql"
)

// Issuer separates a single submission from read-only recovery. Transport
// failures must return Unavailable. No runtime transport is registered.
type Issuer interface {
	Submit(context.Context, Payload) Reply
	Lookup(context.Context, Key) Reply
}

// WSFE is the reduced ARCA adapter boundary for the synthetic invoice.
type WSFE interface {
	FECAESolicitar(context.Context, Payload) Reply
	FECompConsultar(context.Context, Key) Reply
}

type ARCA struct{ Service WSFE }

func (a ARCA) Submit(ctx context.Context, p Payload) Reply { return a.Service.FECAESolicitar(ctx, p) }
func (a ARCA) Lookup(ctx context.Context, k Key) Reply     { return a.Service.FECompConsultar(ctx, k) }

// IssueCheck is an offline integration seam only. The preview's Sale.ID is
// the stable saved check ID, even after finalization. The caller supplies a
// confirmed attempt with a reserved number. Never call from a POS event.
func IssueCheck(ctx context.Context, db *sql.DB, a Attempt, provider Issuer) error {
	p := a.Payload()
	if exact, err := a.confirmed.WithReservedNumber(p.Key.Number); err != nil || exact != a {
		return ErrAttempt
	}
	sale := a.confirmed.preview.sale
	var ref string
	err := db.QueryRowContext(ctx, `SELECT c.record_id FROM pos_table_checks c JOIN outlets o ON o.id=c.outlet_id
 WHERE o.entity_id=$1 AND c.outlet_id=$2 AND c.id=$3 AND c.total_minor=$4`,
		sale.Scope.EntityID, sale.Scope.OutletID, sale.ID, sale.TotalMinor).Scan(&ref)
	if err != nil {
		return err
	}
	// Autocommit before I/O. A crash even immediately before Submit blocks
	// further submissions. Conflicting voucher numbers fail closed as well.
	k := p.Key
	args := []any{ref, k.Issuer, k.PointOfSale, k.DocumentType, k.Number, p.IssueDate}
	result, err := db.ExecContext(ctx, `INSERT INTO pos_fiscal_attempts
 (check_record_id,issuer,point,document_type,number,issue_date)
 VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (check_record_id) DO NOTHING`, args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	var decision Decision
	if n == 1 {
		decision, err = AfterSubmit(a, provider.Submit(ctx, p))
	} else {
		var issued bool
		err = db.QueryRowContext(ctx, `SELECT b.check_record_id IS NOT NULL FROM pos_fiscal_attempts a
 LEFT JOIN pos_fiscal_authorizations b USING(check_record_id)
 WHERE a.check_record_id=$1 AND issuer=$2 AND point=$3 AND document_type=$4 AND number=$5 AND issue_date=$6`, args...).Scan(&issued)
		if err != nil || issued {
			return err
		}
		prior, _ := AfterSubmit(a, Reply{Outcome: Unavailable})
		decision, err = AfterLookup(prior, a, provider.Lookup(ctx, k))
	}
	if err != nil {
		return err
	}
	code, expiry, ok := decision.Authorization()
	if !ok {
		return ErrUnavailable
	}
	_, err = db.ExecContext(ctx, `INSERT INTO pos_fiscal_authorizations(check_record_id,code,expires_on)
 VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, ref, code, expiry)
	return err
}
