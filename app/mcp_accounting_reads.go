package main

import (
	"database/sql"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/mbaragiola/gomar/app/internal/documentref"
)

func (a *app) registerMCPAccountingReads(add func(string, string, http.HandlerFunc)) {
	add(mcpWorkspaceBase+"/documents", http.MethodGet, a.mcpRead(mcpAccountingDocuments))
	add(mcpWorkspaceBase+"/removed-drafts", http.MethodGet, a.mcpRead(mcpRemovedDrafts))
	add(mcpWorkspaceBase+"/document-totals", http.MethodGet, a.mcpRead(mcpDocumentTotals))
	add(mcpWorkspaceBase+"/suppliers", http.MethodGet, a.mcpRead(a.mcpAccountingSuppliers))
	add(mcpWorkspaceBase+"/payments-summary", http.MethodGet, a.mcpRead(mcpPaymentStatusCounts))
	add(mcpWorkspaceBase+"/reconciliation-summary", http.MethodGet, a.mcpRead(mcpReconciliationStatusCounts))
}

func mcpAccountingCursor(r *http.Request) (int64, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return 0, badInput
	}
	return mcpAccountingCursorValues(query)
}

func mcpAccountingCursorValues(query url.Values) (int64, error) {
	if len(query) == 0 {
		return 0, nil
	}
	if len(query) != 1 || len(query["after_id"]) != 1 {
		return 0, badInput
	}
	cursor, err := strconv.ParseInt(query.Get("after_id"), 10, 64)
	if err != nil || cursor <= 0 {
		return 0, badInput
	}
	return cursor, nil
}

type mcpDocumentMetadata struct {
	ID       int64   `json:"id"`
	Type     string  `json:"type"`
	Status   string  `json:"status"`
	Supplier int64   `json:"supplier_id"`
	Issue    string  `json:"issue_date"`
	Due      *string `json:"due_date,omitempty"`
	Currency string  `json:"currency"`
	Total    int64   `json:"total_minor"`
}

func mcpAccountingDocuments(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, badInput
	}
	reference, validReference := documentref.TakeQuery(query)
	draftOnly, validStatus := documentref.TakeDraftStatus(query)
	if !validReference || !validStatus || draftOnly && reference != nil {
		return nil, badInput
	}
	cursor, err := mcpAccountingCursorValues(query)
	if err != nil {
		return nil, err
	}
	outlet, err := mcpWorkspaceOutlet(r, tx, s)
	if err != nil {
		return nil, err
	}
	statement := `SELECT d.id,d.document_type,d.status,d.supplier_id,
		d.issue_date,d.due_date,d.currency,d.total_minor FROM documents d
		JOIN suppliers p ON p.id=d.supplier_id AND p.entity_id=d.entity_id
		WHERE d.entity_id=$1 AND d.outlet_id=$2 AND d.id>$3 AND d.deleted_at IS NULL`
	args := []any{s.ID, outlet, cursor, mcpPageSize + 1}
	limit := " ORDER BY d.id LIMIT $4"
	if reference != nil || draftOnly {
		statement = `SELECT d.id,d.document_type,d.status,d.supplier_id,d.issue_date,d.due_date,d.currency,d.total_minor` +
			documentScope + " AND d.id>$4"
		args = []any{s.ID, s.id, outlet, cursor, mcpPageSize + 1}
		limit = " ORDER BY d.id LIMIT $5"
		if draftOnly {
			statement += " AND d.status='draft'"
		} else {
			statement += " AND d.document_type=$6 AND d.letter=$7 AND d.point_of_sale=$8 AND d.number=$9"
			args = append(args, reference.DocumentType, reference.Letter, reference.PointOfSale, reference.Number)
		}
	}
	rows, err := tx.QueryContext(r.Context(), statement+limit, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := struct {
		Documents    []mcpDocumentMetadata  `json:"documents"`
		NextID       int64                  `json:"next_id,omitempty"`
		Reference    *documentref.Reference `json:"printed_reference,omitempty"`
		StatusFilter string                 `json:"status_filter,omitempty"`
	}{Documents: []mcpDocumentMetadata{}, Reference: reference}
	if draftOnly {
		result.StatusFilter = documentref.DraftStatus
	}
	for rows.Next() {
		var d mcpDocumentMetadata
		if err := rows.Scan(&d.ID, &d.Type, &d.Status, &d.Supplier, &d.Issue, &d.Due, &d.Currency, &d.Total); err != nil {
			return nil, err
		}
		result.Documents = append(result.Documents, d)
	}
	if len(result.Documents) > mcpPageSize {
		result.Documents = result.Documents[:mcpPageSize]
		result.NextID = result.Documents[mcpPageSize-1].ID
	}
	return result, rows.Err()
}

type mcpDocumentCurrencyTotal struct {
	Currency   string `json:"currency"`
	Count      int64  `json:"count"`
	TotalMinor string `json:"total_minor"`
}

func mcpDocumentTotals(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	dates, err := documentTotalsRange(r, false)
	if err != nil {
		return nil, err
	}
	outlet, err := mcpWorkspaceOutlet(r, tx, s)
	if err != nil {
		return nil, err
	}
	// Same input rows and credit-note polarity as the browser's documentTotals.
	query := `SELECT d.currency,COUNT(*),
  SUM(CASE WHEN d.document_type='credit_note' THEN -d.total_minor::numeric ELSE d.total_minor::numeric END)::text` + documentScope
	args := []any{s.ID, s.id, outlet}
	if dates != nil {
		query += documentTotalsDateClause
		args = append(args, dates.From, dates.To)
	}
	rows, err := tx.QueryContext(r.Context(), query+` GROUP BY d.currency ORDER BY d.currency COLLATE "C"`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := struct {
		Count  int64                      `json:"count"`
		Totals []mcpDocumentCurrencyTotal `json:"totals"`
		Dates  *documentref.DateRange     `json:"date_range,omitempty"`
	}{Totals: []mcpDocumentCurrencyTotal{}, Dates: dates}
	for rows.Next() {
		var total mcpDocumentCurrencyTotal
		if err := rows.Scan(&total.Currency, &total.Count, &total.TotalMinor); err != nil {
			return nil, err
		}
		result.Count += total.Count
		result.Totals = append(result.Totals, total)
	}
	return result, rows.Err()
}

func (a *app) mcpAccountingSuppliers(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	cursor, err := mcpAccountingCursor(r)
	if err != nil {
		return nil, err
	}
	if err := requireSupplierOutlet(tx, s.entityMembership); err != nil {
		return nil, err
	}
	if _, err := mcpWorkspaceOutlet(r, tx, s); err != nil {
		return nil, err
	}
	revision := "NULL::bigint"
	if a.supplierNameProposalsEnabled() && slices.Contains(capabilities[s.role], "manage_suppliers") {
		revision = "revision"
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT id,name,`+revision+` FROM suppliers
		WHERE entity_id=$1 AND active=TRUE AND id>$2 ORDER BY id LIMIT $3`, s.ID, cursor, mcpPageSize+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type supplierItem struct {
		mcpPlace
		Revision *int64 `json:"revision,omitempty"`
	}
	result := struct {
		Suppliers []supplierItem `json:"suppliers"`
		NextID    int64          `json:"next_id,omitempty"`
	}{Suppliers: []supplierItem{}}
	for rows.Next() {
		var item supplierItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Revision); err != nil {
			return nil, err
		}
		result.Suppliers = append(result.Suppliers, item)
	}
	if len(result.Suppliers) > mcpPageSize {
		result.Suppliers = result.Suppliers[:mcpPageSize]
		result.NextID = result.Suppliers[mcpPageSize-1].ID
	}
	return result, rows.Err()
}

func mcpPaymentStatusCounts(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	if r.URL.RawQuery != "" {
		return nil, badInput
	}
	if !slices.Contains(capabilities[s.role], recordPayments) {
		return nil, forbiddenRole
	}
	if err := requireFinancialOutlet(tx, s.entityMembership); err != nil {
		return nil, err
	}
	outlet, err := mcpWorkspaceOutlet(r, tx, s)
	if err != nil {
		return nil, err
	}
	var counts struct {
		Draft     int64 `json:"draft"`
		Posted    int64 `json:"posted"`
		Reversed  int64 `json:"reversed"`
		Reversals int64 `json:"reversals"`
	}
	err = tx.QueryRowContext(r.Context(), `SELECT
		COUNT(*) FILTER(WHERE kind='payment' AND status='draft'),
		COUNT(*) FILTER(WHERE kind='payment' AND status='posted'),
		COUNT(*) FILTER(WHERE kind='payment' AND status='reversed'),
		COUNT(*) FILTER(WHERE kind='reversal')
		FROM ap_payments WHERE entity_id=$1 AND outlet_id=$2`, s.ID, outlet).
		Scan(&counts.Draft, &counts.Posted, &counts.Reversed, &counts.Reversals)
	return counts, err
}

func mcpReconciliationStatusCounts(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	if r.URL.RawQuery != "" {
		return nil, badInput
	}
	if !slices.Contains(capabilities[s.role], "reconcile_financial_data") {
		return nil, forbiddenRole
	}
	outlet, err := mcpWorkspaceOutlet(r, tx, s)
	if err != nil {
		return nil, err
	}
	var counts struct {
		Draft  int64 `json:"draft"`
		Review int64 `json:"review"`
		Closed int64 `json:"closed"`
	}
	err = tx.QueryRowContext(r.Context(), `SELECT
		COUNT(*) FILTER(WHERE r.state='draft'),
		COUNT(*) FILTER(WHERE r.state='review'),
		COUNT(*) FILTER(WHERE r.state='closed')`+mcpReconciliationRunScope,
		s.ID, outlet, s.id, s.outlet.Valid).Scan(&counts.Draft, &counts.Review, &counts.Closed)
	return counts, err
}
