package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"log"
	"time"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

const receiptLifetime = 24 * time.Hour

// Persist one intent before dispatch. An interrupted request may have reached
// Meta. A repeated webhook can finish the event but cannot repeat the send.
func (b *whatsappBot) sendReply(ctx context.Context, event []byte, to, text string) error {
	c := b.cfg
	result, err := b.db.ExecContext(ctx, `INSERT INTO whatsapp_receipts(attempt,outlet,recipient,started)
 SELECT $1,o.record_id,$2,$3 FROM reservation_public_branches p JOIN outlets o ON o.id=p.outlet_id
 JOIN entities e ON e.id=o.entity_id
 WHERE p.business_slug=$4 AND p.slug=$5 AND p.venue=$6 AND p.enabled AND o.active AND e.active
 AND NOT EXISTS (SELECT 1 FROM whatsapp_connection c WHERE c.outlet=o.record_id AND (c.binding IS DISTINCT FROM $7 OR (c.phase<>'active' AND c.attempt IS DISTINCT FROM $1)))
 AND NOT EXISTS (SELECT 1 FROM whatsapp_queue q WHERE q.event_key=$1 AND q.expires<=$3)
 ON CONFLICT DO NOTHING`, event, b.digest("recipient", to), b.now().Unix(), c.Business, c.Branch, c.Venue, b.number().binding)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return nil
	}
	return b.dispatchReply(ctx, event, to, text)
}

func (b *whatsappBot) dispatchReply(ctx context.Context, event []byte, to, text string) error {
	id, err := b.sendMessage(ctx, to, text, hex.EncodeToString(event))
	if err == errWhatsAppRejected {
		if _, updateErr := b.db.ExecContext(ctx, "UPDATE whatsapp_receipts SET state='failed' WHERE attempt=$1 AND state='unknown'", event); updateErr != nil {
			return updateErr
		}
	}
	if err != nil {
		return err
	}
	_, err = b.db.ExecContext(ctx, `UPDATE whatsapp_receipts SET message_key=$2,
 state=CASE WHEN state='unknown' THEN 'accepted' ELSE state END
 WHERE attempt=$1 AND (message_key IS NULL OR message_key=$2)`, event, b.digest("message", id))
	return err
}

// Delivery evidence outranks a failure, and a read outranks delivery.
// A status may arrive before the send response binds the provider ID.
func (b *whatsappBot) receipt(ctx context.Context, s publicwhatsapp.Status) error {
	var attempt []byte
	if s.Callback != "" {
		raw, err := hex.DecodeString(s.Callback)
		if err != nil || len(raw) != 32 {
			return nil
		}
		attempt = raw
	}
	var state string
	err := b.db.QueryRowContext(ctx, `UPDATE whatsapp_receipts SET message_key=$1,state=CASE
 WHEN state='read' OR $4='read' THEN 'read'
 WHEN state='delivered' OR $4='delivered' THEN 'delivered'
 WHEN state='failed' OR $4='failed' THEN 'failed' ELSE 'accepted' END
 WHERE recipient=$2 AND started>$5 AND started<=$6
 AND (($3::bytea IS NULL AND message_key=$1) OR (attempt=$3 AND (message_key IS NULL OR message_key=$1))) RETURNING state`,
		b.digest("message", s.ID), b.digest("recipient", s.Recipient), attempt, s.State, b.now().Add(-receiptLifetime).Unix(), s.Timestamp+60).Scan(&state)
	if err == sql.ErrNoRows {
		return nil
	}
	if err == nil && state == "failed" && s.State == "failed" && s.Code > 0 {
		log.Printf("WhatsApp delivery failed (provider code %d)", s.Code)
	}
	return err
}

func deliverySummary(ctx context.Context, tx *sql.Tx, outlet int64) (mcpclient.DeliverySummary, error) {
	var v mcpclient.DeliverySummary
	err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE state='accepted'),count(*) FILTER(WHERE state='delivered'),
 count(*) FILTER(WHERE state='read'),count(*) FILTER(WHERE state='failed'),count(*) FILTER(WHERE state='unknown'),
 coalesce(max(started) FILTER(WHERE state='failed'),0),
 EXISTS(SELECT 1 FROM whatsapp_queue q JOIN outlets branch ON branch.record_id=q.outlet
 WHERE branch.id=$1 AND q.expires>$3 AND q.queued<=$3-30)
 FROM whatsapp_receipts r JOIN outlets o ON o.record_id=r.outlet WHERE o.id=$1 AND started>$2`, outlet, time.Now().Add(-receiptLifetime).Unix(), time.Now().Unix()).Scan(&v.Accepted, &v.Delivered, &v.Read, &v.Failed, &v.Unknown, &v.LastFailure, &v.Delayed)
	return v, err
}

func (a *app) pruneReceipts(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if _, err := a.db.ExecContext(ctx, "DELETE FROM whatsapp_receipts WHERE started<=$1", time.Now().Add(-receiptLifetime).Unix()); err != nil && ctx.Err() == nil {
			log.Print("WhatsApp receipt cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
