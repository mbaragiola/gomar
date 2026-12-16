package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode"
)

type ziggyReview struct {
	Revision   int64       `json:"revision"`
	Facts      ziggyFacts  `json:"facts"`
	Previous   *ziggyFacts `json:"previous,omitempty"`
	Author     string      `json:"author"`
	Reviewed   int64       `json:"reviewed"`
	Menu       string      `json:"menu"`
	Changed    bool        `json:"changed"`
	Configured bool        `json:"configured"`
}

func validZiggyFacts(f ziggyFacts) bool {
	for _, v := range []string{f.Address, f.Hours, f.Seating, f.Vegan, f.Vegetarian} {
		if len(v) > 480 || strings.IndexFunc(v, unicode.IsControl) >= 0 || strings.TrimSpace(v) != v {
			return false
		}
	}
	return true
}

// Compare the uploaded bytes and link, never read the PDF as instructions.
func readZiggyReview(ctx context.Context, q sqlQueryRower, outlet int64, defaults ziggyFacts) (ziggyReview, error) {
	var r ziggyReview
	var current, previous []byte
	var publishedMenu string
	err := q.QueryRowContext(ctx, `SELECT coalesce(z.revision,0),z.facts,prior.facts,coalesce(u.username,''),coalesce(z.reviewed,0),coalesce(z.menu,''),
 encode(sha256(coalesce(sha256(m.body),'') || convert_to(coalesce(w.menu_url,''),'UTF8')),'hex')
 FROM outlets o LEFT JOIN LATERAL (SELECT * FROM ziggy_answers WHERE outlet=o.record_id ORDER BY revision DESC LIMIT 1) z ON true
 LEFT JOIN ziggy_answers prior ON prior.outlet=o.record_id AND prior.revision=z.revision-1
 LEFT JOIN users u ON u.record_id=z.author LEFT JOIN reservation_menus m ON m.outlet_id=o.id
 LEFT JOIN whatsapp_options w ON w.outlet_record_id=o.record_id WHERE o.id=$1`, outlet).Scan(&r.Revision, &current, &previous, &r.Author, &r.Reviewed, &publishedMenu, &r.Menu)
	if err != nil {
		return r, err
	}
	r.Facts = defaults
	// The initial profile has no proof of which menu it describes.
	r.Changed = defaults.Vegan != "" || defaults.Vegetarian != ""
	if current != nil {
		if err = json.Unmarshal(current, &r.Facts); err != nil {
			return r, err
		}
		r.Changed = publishedMenu != r.Menu
		r.Previous = &defaults
		if previous != nil {
			err = json.Unmarshal(previous, r.Previous)
		}
	}
	return r, err
}

func (a *app) ziggyAnswers(r *http.Request, tx *sql.Tx, m entityMembership, body []byte) (int, any, error) {
	outlet, err := pathID(r, "outlet")
	if err != nil {
		return 0, nil, err
	}
	if err = requireReservationStaff(r.Context(), tx, m, outlet); err != nil {
		return 0, nil, err
	}
	if r.Method == "PUT" {
		if err = lockPostgresOutlet(r.Context(), tx, outlet); err != nil {
			return 0, nil, err
		}
	}
	opts, _, err := a.whatsappOptionsFor(r, tx, outlet)
	if err != nil {
		return 0, nil, err
	}
	review, err := readZiggyReview(r.Context(), tx, outlet, opts.facts)
	if err != nil {
		return 0, nil, err
	}
	if r.Method == "PUT" {
		var in struct {
			Revision int64
			Menu     string
			Facts    *ziggyFacts
			Approve  bool
		}
		if decodeJSON(body, &in) != nil || !in.Approve || in.Facts == nil || !validZiggyFacts(*in.Facts) {
			return 0, nil, badInput
		}
		if review.Revision != in.Revision || review.Menu != in.Menu {
			return 0, nil, problem{409, "Cambió la carta o se publicó otra versión. Volvé a cargar y revisá las respuestas."}
		}
		raw, err := json.Marshal(in.Facts)
		if err != nil {
			return 0, nil, err
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO ziggy_answers(outlet,revision,facts,menu,reviewed,author)
 SELECT o.record_id,$1,$2,$3,$4,u.record_id FROM outlets o,users u WHERE o.id=$5 AND u.id=$6`, review.Revision+1, string(raw), review.Menu, time.Now().Unix(), outlet, m.userID)
		if err != nil {
			return 0, nil, err
		}
		review, err = readZiggyReview(r.Context(), tx, outlet, opts.facts)
		if err != nil {
			return 0, nil, err
		}
	}
	review.Configured = opts.ziggy
	return 200, review, nil
}

func (r ziggyReview) guestFacts() ziggyFacts {
	if r.Changed {
		r.Facts.Vegan = ""
		r.Facts.Vegetarian = ""
	}
	return r.Facts
}
