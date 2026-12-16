package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

func (b *whatsappBot) requestStaff(ctx context.Context, tx *sql.Tx, chat []byte, guest string, sent int64) error {
	c := b.cfg
	suffix := ""
	if len(guest) > 4 {
		suffix = guest[len(guest)-4:]
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_handoffs(id,outlet,chat_key,suffix,requested)
 SELECT $1,o.record_id,$2,$3,$4 FROM reservation_public_branches p JOIN outlets o ON o.id=p.outlet_id
 WHERE p.business_slug=$5 AND p.slug=$6 AND p.venue=$7 AND p.enabled AND o.active
 ON CONFLICT(chat_key) WHERE closed IS NULL DO NOTHING`, newRecordUUIDv7(b.now()), chat, suffix, sent, c.Business, c.Branch, c.Venue)
	return err
}

type staffRequest struct {
	ID        string `json:"id"`
	Suffix    string `json:"suffix"`
	Requested int64  `json:"requested"`
	Assigned  string `json:"assigned"`
	Mine      bool   `json:"mine"`
	Answered  int64  `json:"answered"`
	Closed    int64  `json:"closed"`
	ClosedBy  string `json:"closed_by"`
	Revision  int64  `json:"revision"`
}

type staffRequestPage struct {
	Items      []staffRequest  `json:"items"`
	Offset     int             `json:"offset"`
	Total      int             `json:"total"`
	Waiting    int             `json:"waiting"`
	WaitingIDs json.RawMessage `json:"waiting_ids"`
}

func staffRequests(r *http.Request, tx *sql.Tx, m entityMembership, body []byte) (int, any, error) {
	outlet, err := pathID(r, "outlet")
	if err != nil {
		return 0, nil, err
	}
	if err = requireReservationStaff(r.Context(), tx, m, outlet); err != nil {
		return 0, nil, err
	}
	page := staffRequestPage{Items: []staffRequest{}}
	if value := r.URL.Query().Get("offset"); value != "" {
		page.Offset, err = strconv.Atoi(value)
		if err != nil || page.Offset < 0 || page.Offset%100 != 0 {
			return 0, nil, badInput
		}
	}
	cutoff := time.Now().Add(-24 * time.Hour).Unix()
	if r.Method == "POST" {
		var in struct {
			ID, Action string
			Revision   int64
		}
		if decodeJSON(body, &in) != nil || canonicalRecordUUID(in.ID) == "" || in.Revision < 1 {
			return 0, nil, badInput
		}
		if err = lockPostgresOutlet(r.Context(), tx, outlet); err != nil {
			return 0, nil, err
		}
		fresh, err := scopedMembership(tx, m.userID, m.ID, "")
		if err != nil {
			return 0, nil, err
		}
		if err = requireReservationStaff(r.Context(), tx, fresh, outlet); err != nil {
			return 0, nil, err
		}
		result, err := tx.ExecContext(r.Context(), `UPDATE whatsapp_handoffs h SET revision=revision+1,
 assigned=CASE $1 WHEN 'claim' THEN u.record_id WHEN 'release' THEN NULL ELSE assigned END,
 closed=CASE WHEN $1='close' THEN $6::bigint END,closed_by=CASE WHEN $1='close' THEN u.record_id END
 FROM users u,outlets o WHERE u.id=$2 AND o.id=$3 AND h.outlet=o.record_id AND h.id=$4 AND h.revision=$5
 AND h.closed IS NULL AND h.requested>$7 AND (($1='claim' AND h.assigned IS NULL)
 OR ($1='release' AND h.assigned IS NOT NULL) OR ($1='close' AND h.assigned=u.record_id))`, in.Action, m.userID, outlet, in.ID, in.Revision, time.Now().Unix(), cutoff)
		if err != nil {
			return 0, nil, err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return 0, nil, problem{409, "La solicitud cambió. Actualizá la lista."}
		}
	}
	// Keep the alert identities independent of which page the operator is reading.
	err = tx.QueryRowContext(r.Context(), `SELECT count(*),count(*) FILTER(WHERE h.closed IS NULL AND h.answered IS NULL),
 coalesce(json_agg(h.id) FILTER(WHERE h.closed IS NULL AND h.answered IS NULL),'[]')
 FROM whatsapp_handoffs h JOIN outlets o ON o.record_id=h.outlet
 WHERE o.id=$1 AND h.requested>$2`, outlet, cutoff).Scan(&page.Total, &page.Waiting, &page.WaitingIDs)
	if err != nil {
		return 0, nil, err
	}
	page.Offset = min(page.Offset, (max(1, page.Total)-1)/100*100)
	rows, err := tx.QueryContext(r.Context(), `SELECT h.id,CASE WHEN h.closed IS NULL THEN h.suffix ELSE '' END,h.requested,
 coalesce(a.username,''),coalesce(a.id=$2,false),coalesce(h.answered,0),coalesce(h.closed,0),coalesce(c.username,''),h.revision
 FROM whatsapp_handoffs h JOIN outlets o ON o.record_id=h.outlet
 LEFT JOIN users a ON a.record_id=h.assigned LEFT JOIN users c ON c.record_id=h.closed_by
 WHERE o.id=$1 AND requested>$3 ORDER BY h.closed IS NOT NULL,h.answered IS NOT NULL,h.requested,h.id LIMIT 100 OFFSET $4`, outlet, m.userID, cutoff, page.Offset)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var v staffRequest
		if err = rows.Scan(&v.ID, &v.Suffix, &v.Requested, &v.Assigned, &v.Mine, &v.Answered, &v.Closed, &v.ClosedBy, &v.Revision); err != nil {
			return 0, nil, err
		}
		page.Items = append(page.Items, v)
	}
	return 200, page, rows.Err()
}
