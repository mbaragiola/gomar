package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
)

const nanosPerCent = 10_000_000

type aiPrices struct {
	input, output int64
	until         time.Time
	enabled       bool
}

func (b *whatsappBot) pricing() aiPrices {
	until, _ := time.Parse(time.RFC3339, b.cfg.AIRatesUntil)
	return aiPrices{b.cfg.AIInputNanos, b.cfg.AIOutputNanos, until, b.openAIKey != ""}
}

func (p aiPrices) reserve(now time.Time) int64 {
	if !p.enabled || !now.Before(p.until) || p.input <= 0 || p.output <= 0 || p.input > 1e9 || p.output > 1e9 {
		return 0
	}
	// Fixed two-message request under 2 KiB, plus headroom for framing.
	return 4096*p.input + 64*p.output
}

func aiMonth(now time.Time) (string, time.Time) {
	local := now.In(reservationLocation)
	return local.Format("2006-01"), time.Date(local.Year(), local.Month()+1, 1, 0, 0, 0, 0, reservationLocation)
}

func budgetSummary(ctx context.Context, q sqlQueryRower, outlet int64, p aiPrices, now time.Time) (mcpclient.AIBudget, error) {
	month, reset := aiMonth(now)
	hold := p.reserve(now)
	s := mcpclient.AIBudget{Currency: "USD", Reset: reset.Unix(), Enabled: p.enabled, Priced: hold > 0}
	err := q.QueryRowContext(ctx, `SELECT coalesce(b.cents,0),coalesce(b.revision,0),
 coalesce(sum(c.nanos),0),count(*) FILTER (WHERE c.pending)
 FROM outlets o LEFT JOIN whatsapp_ai_budget b ON b.outlet=o.record_id
 LEFT JOIN whatsapp_ai_calls c ON c.outlet=b.outlet AND c.month=$2
 WHERE o.id=$1 GROUP BY o.id,b.cents,b.revision`, outlet, month).Scan(&s.Cents, &s.Revision, &s.Nanos, &s.Pending)
	s.Exhausted = hold > 0 && s.Nanos+hold > s.Cents*nanosPerCent
	return s, err
}

func (a *app) aiBudget(r *http.Request, tx *sql.Tx, m entityMembership, body []byte) (int, any, error) {
	ctx := r.Context()
	outlet, err := pathID(r, "outlet")
	if err != nil {
		return 0, nil, err
	}
	if err = requireReservationStaff(ctx, tx, m, outlet); err != nil {
		return 0, nil, err
	}
	opts, _, err := a.whatsappOptionsFor(r, tx, outlet)
	if err != nil {
		return 0, nil, err
	}
	if r.Method == "PUT" {
		var in struct {
			Cents, Revision int64
			Approve         bool
		}
		if decodeJSON(body, &in) != nil || !in.Approve || in.Cents < 0 || in.Cents > 100000000 {
			return 0, nil, badInput
		}
		if err = lockPostgresOutlet(ctx, tx, outlet); err != nil {
			return 0, nil, err
		}
		s, err := budgetSummary(ctx, tx, outlet, opts.pricing, time.Now())
		if err != nil {
			return 0, nil, err
		}
		if s.Revision != in.Revision {
			return 0, nil, problem{409, "Cambió el límite. Volvé a cargar antes de aprobar."}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO whatsapp_ai_budget(outlet,cents,revision,author)
 SELECT o.record_id,$1,1,u.record_id FROM outlets o,users u WHERE o.id=$2 AND u.id=$3
 ON CONFLICT(outlet) DO UPDATE SET cents=excluded.cents,revision=whatsapp_ai_budget.revision+1,author=excluded.author`, in.Cents, outlet, m.userID)
		if err != nil {
			return 0, nil, err
		}
	}
	s, err := budgetSummary(ctx, tx, outlet, opts.pricing, time.Now())
	return 200, s, err
}

type aiTurn struct {
	outlet int64
	event  string
	chat   []byte
	now    time.Time
}

func (b *whatsappBot) reserveCall(ctx context.Context, t aiTurn) bool {
	if len(t.chat) == 0 || t.event == "" || b.db == nil {
		return false
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return false
	}
	defer tx.Rollback()
	var cents int64
	if tx.QueryRowContext(ctx, `SELECT cents FROM whatsapp_ai_budget WHERE outlet=(SELECT record_id FROM outlets WHERE id=$1) FOR UPDATE`, t.outlet).Scan(&cents) != nil || cents == 0 {
		return false
	}
	now := b.now()
	hold := b.pricing().reserve(now)
	if hold == 0 {
		return false
	}
	month, _ := aiMonth(now)
	// A new statement after acquiring the lock sees all earlier commitments.
	res, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_ai_calls(event,outlet,month,chat,nanos)
 SELECT $1,o.record_id,$2,$3,$4 FROM outlets o WHERE o.id=$5 AND
 (SELECT coalesce(sum(nanos),0)+$4::bigint <= $6::bigint AND count(*) FILTER(WHERE chat=$3)<12 FROM whatsapp_ai_calls WHERE outlet=o.record_id AND month=$2)
 ON CONFLICT(event) DO NOTHING`, t.event, month, t.chat, hold, t.outlet, cents*nanosPerCent)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n == 1 && tx.Commit() == nil
}

func (b *whatsappBot) reconcile(ctx context.Context, t aiTurn, input, output int64) bool {
	if input < 1 || input > 4096 || output < 1 || output > 64 {
		return false
	}
	p := b.pricing()
	result, err := b.db.ExecContext(ctx, `UPDATE whatsapp_ai_calls SET nanos=$1,pending=false WHERE event=$2 AND pending AND nanos>=$1`, input*p.input+output*p.output, t.event)
	if err != nil {
		return false
	}
	n, err := result.RowsAffected()
	return err == nil && n == 1
}
