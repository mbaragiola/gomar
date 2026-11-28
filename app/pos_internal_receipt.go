package main

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/mbaragiola/gomar/app/internal/postime"
)

type posReceiptLine struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	Subtotal int64  `json:"subtotal"`
}

type posInternalReceipt struct {
	SaleID   int64
	Entity   string
	Outlet   string
	Recorded string
	Method   string
	Total    int64
	Lines    []posReceiptLine
}

const receiptPrintScript = "document.getElementById('print').addEventListener('click', () => window.print());"

var receiptPrintHash = func() string {
	hash := sha256.Sum256([]byte(receiptPrintScript))
	return base64.StdEncoding.EncodeToString(hash[:])
}()

//go:embed pos_internal_receipt.html
var posReceiptHTML string

var posReceiptTemplate = template.Must(template.New("receipt").Funcs(template.FuncMap{
	"money":       func(minor int64) string { return "$ " + strings.Replace(payableMoney(minor), ".", ",", 1) },
	"printScript": func() template.JS { return template.JS(receiptPrintScript) },
}).Parse(posReceiptHTML))

func (a *app) loadPOSInternalReceipt(r *http.Request, tx *sql.Tx, member entityMembership, outlet int64) (posInternalReceipt, error) {
	var receipt posInternalReceipt
	if !posSellingRole(member.role) {
		return receipt, forbiddenRole
	}
	row, err := a.scopedPOSSaleRow(r, tx, member, outlet, `s.id,(SELECT name FROM outlets WHERE id=s.outlet_id),
		s.recorded_at,s.payment_method,s.total_minor,
		COALESCE((SELECT jsonb_agg(jsonb_build_object('name',v.name,'quantity',i.quantity,'subtotal',v.price_minor*i.quantity) ORDER BY i.product_id)
		FROM pos_sale_items i JOIN pos_product_versions v ON (v.product_id,v.outlet_id,v.revision)=(i.product_id,i.outlet_id,i.revision)
		WHERE i.sale_id=s.id AND i.outlet_id=s.outlet_id),'[]'::jsonb)`)
	if err != nil {
		return receipt, err
	}
	var recorded, method string
	var items []byte
	if err := row.Scan(&receipt.SaleID, &receipt.Outlet, &recorded, &method, &receipt.Total, &items); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return receipt, posSaleTimeMissing
		}
		return receipt, err
	}
	timestamp, ok := postime.ParseUTC(recorded)
	if !ok {
		return receipt, errors.New("invalid POS receipt time")
	}
	if err := json.Unmarshal(items, &receipt.Lines); err != nil {
		return receipt, err
	}
	if len(receipt.Lines) == 0 {
		return receipt, posSaleTimeMissing
	}
	receipt.Entity = member.Name
	receipt.Recorded = timestamp.In(payablesLocation).Format("02/01/2006 15:04")
	receipt.Method = map[string]string{"efectivo": "Efectivo", "debito": "Tarjeta de débito", "credito": "Tarjeta de crédito",
		"transferencia": "Transferencia bancaria", "qr_modo": "QR MODO", "qr_mercado_pago": "QR Mercado Pago"}[method]
	if receipt.Method == "" {
		return receipt, errors.New("invalid POS receipt payment method")
	}
	return receipt, nil
}

func (a *app) posInternalReceiptPage(w http.ResponseWriter, r *http.Request, u user) error {
	if r.URL.RawPath != "" || len(r.Header.Values("Authorization")) != 0 {
		return badInput
	}
	entity, err := pathID(r, "entity")
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	member, err := scopedMembership(tx, u.id, entity, "read_business_data")
	if err != nil {
		return err
	}
	outlet, err := posOutlet(r, tx, member)
	if err != nil {
		return err
	}
	receipt, err := a.loadPOSInternalReceipt(r, tx, member, outlet)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; style-src 'unsafe-inline'; script-src 'sha256-"+receiptPrintHash+"'")
	return posReceiptTemplate.Execute(w, receipt)
}

func (a *app) mcpPOSReceiptHandoff(r *http.Request, tx *sql.Tx, scope mcpTokenScope) (any, error) {
	if !scope.outlet.Valid {
		return nil, missingOutlet
	}
	outlet, err := mcpWorkspaceOutlet(r, tx, scope)
	if err != nil {
		return nil, err
	}
	if _, err := a.loadPOSInternalReceipt(r, tx, scope.entityMembership, outlet); err != nil {
		return nil, err
	}
	return mcpclient.POSReceiptHandoff{HandoffURL: mcpclient.POSReceiptURL(scope.ID, outlet, r.PathValue("request"))}, nil
}
