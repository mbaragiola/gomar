package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

// A number has its own bounded backlog. Lock only while checking capacity
// and inserting, so callbacks for the same chat get a stable order.
func (b *whatsappBot) enqueue(ctx context.Context, m publicwhatsapp.Message) error {
	if m.Staff {
		return b.connectedMessage(ctx, m)
	}
	now := b.now().Unix()
	number := b.digest("queue", b.cfg.Venue)
	event := b.digest("event", m.ID)
	chat := b.digest("chat", m.Guest)
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", int64(binary.BigEndian.Uint64(number))); err != nil {
		return err
	}
	var duplicate bool
	var size int
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM whatsapp_queue WHERE event_key=$1 UNION ALL SELECT 1 FROM whatsapp_events WHERE event_key=$1 AND state='completed'),(SELECT count(*) FROM whatsapp_queue WHERE number_key=$2 AND expires>$3)`, event, number, now).Scan(&duplicate, &size)
	if err != nil || duplicate {
		return err
	}
	if err = b.recordGuest(ctx, tx, m); err != nil {
		return err
	}
	if isOptOut(m) {
		if _, err = tx.ExecContext(ctx, "INSERT INTO whatsapp_events(event_key,sent_at) VALUES($1,$2) ON CONFLICT DO NOTHING", event, m.Sent.Unix()); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		if b.now().Sub(m.Sent) >= 23*time.Hour || b.cfg.TestNumber || b.cfg.ConnectionOffline || !b.cfg.PrivacyNoticeChecked {
			return nil
		}
		return b.sendReply(ctx, event, m.Guest, "Listo, eliminamos el vínculo de este chat con tus reservas.")
	}
	if size >= 256 {
		return errWhatsAppEventInProgress
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	aead, err := b.queueCipher()
	if err != nil {
		return err
	}
	payload := aead.Seal(nil, nil, data, event)
	c := b.cfg
	_, err = tx.ExecContext(ctx, `INSERT INTO whatsapp_queue(event_key,number_key,chat_key,outlet,payload,queued,expires)
 SELECT $1,$2,$3,o.record_id,$4,$5,$6 FROM reservation_public_branches p JOIN outlets o ON o.id=p.outlet_id JOIN entities e ON e.id=o.entity_id
 WHERE p.business_slug=$7 AND p.slug=$8 AND p.venue=$9 AND p.enabled AND e.active AND o.active ON CONFLICT DO NOTHING`, event, number, chat, payload, now, min(now+1800, m.Sent.Unix()+23*3600), c.Business, c.Branch, c.Venue)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (b *whatsappBot) queueCipher() (cipher.AEAD, error) {
	block, err := aes.NewCipher(b.digest("queue-encryption", b.cfg.Venue))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (b *whatsappBot) runQueued(ctx context.Context) (bool, error) {
	now := b.now().Unix()
	var event, payload []byte
	var attempts int
	var expires int64
	err := b.db.QueryRowContext(ctx, `WITH candidate AS (
 SELECT q.id FROM whatsapp_queue q WHERE number_key=$1 AND available<=$2 AND expires>$2
 AND NOT EXISTS(SELECT 1 FROM whatsapp_queue prior WHERE prior.number_key=q.number_key AND prior.chat_key=q.chat_key AND prior.id<q.id AND prior.expires>$2)
 ORDER BY q.id LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE whatsapp_queue q SET available=$2+45, attempts=attempts+1 FROM candidate WHERE q.id=candidate.id
 RETURNING q.event_key,q.payload,q.attempts,q.expires`, b.digest("queue", b.cfg.Venue), now).Scan(&event, &payload, &attempts, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	aead, err := b.queueCipher()
	if err != nil {
		return false, err
	}
	raw, err := aead.Open(nil, nil, payload, event)
	if err != nil {
		return false, err
	}
	var m publicwhatsapp.Message
	if err = json.Unmarshal(raw, &m); err != nil {
		return false, err
	}
	job, cancel := context.WithTimeout(ctx, min(25*time.Second, time.Duration(expires-now)*time.Second))
	defer cancel()
	if err = b.connectedMessage(job, m); err != nil {
		return false, err
	}
	_, err = b.db.ExecContext(ctx, "DELETE FROM whatsapp_queue WHERE event_key=$1 AND attempts=$2", event, attempts)
	return true, err
}

func (b *whatsappBot) queueWorker(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		ok, err := b.runQueued(ctx)
		if ok && err == nil {
			continue
		}
		if err != nil && ctx.Err() == nil {
			log.Print("WhatsApp queue processing deferred")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Remove the ciphertext and suppress retries in the same transaction, even
// when no worker ever claimed the event or a processing lease is still open.
const expireWhatsAppQueue = `WITH expired AS (
 DELETE FROM whatsapp_queue WHERE expires<=$1 RETURNING event_key,queued
)
INSERT INTO whatsapp_events(event_key,sent_at,state)
 SELECT event_key,queued,'completed' FROM expired
 ON CONFLICT(event_key) DO UPDATE SET state='completed',claim_token='',lease_until=0`

func (a *app) sweepWhatsAppQueue(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := a.pruneBookingLinks(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Print("WhatsApp booking link cleanup failed")
		}
		if _, err := a.db.ExecContext(ctx, "DELETE FROM whatsapp_handoffs WHERE requested<=$1", time.Now().Add(-24*time.Hour).Unix()); err != nil && ctx.Err() == nil {
			log.Print("WhatsApp handoff cleanup failed")
		}
		var age, retries int64
		if err := a.db.QueryRowContext(ctx, "SELECT coalesce($1-min(queued),0),coalesce(sum(greatest(attempts-1,0)),0) FROM whatsapp_queue WHERE expires>$1", time.Now().Unix()).Scan(&age, &retries); err == nil && age >= 30 {
			log.Printf("WhatsApp queue delayed: oldest_seconds=%d retries=%d", age, retries)
		}
		if _, err := a.db.ExecContext(ctx, expireWhatsAppQueue, time.Now().Unix()); err != nil && ctx.Err() == nil {
			log.Print("WhatsApp queue cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
