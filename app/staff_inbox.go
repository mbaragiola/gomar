package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
)

const inboxBase = "/api/v1/entities/{entity}/outlets/{outlet}/staff-inbox"
const inboxTTL = 7 * 24 * time.Hour

type inboxMember struct {
	Suspended  bool   `json:"suspended"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Linked     bool   `json:"linked"`
	Alias      string `json:"alias,omitempty"`
	RevokeOnly bool   `json:"revoke_only"`
	Self       bool   `json:"self"`
}
type inboxItem struct {
	Duplicate bool   `json:"duplicate"`
	Conflict  bool   `json:"conflict"`
	ID        string `json:"id"`
	Source    string `json:"source"`
	Kind      string `json:"kind"`
	MIME      string `json:"mime"`
	Received  int64  `json:"received"`
}

func inboxPermission(role, kind string) bool {
	c := capabilities[role]
	if kind == "receipt" {
		return slices.Contains(c, recordPayments)
	}
	return kind == "invoice" && (slices.Contains(c, draftCapability) || slices.Contains(c, "review_documents"))
}

func inboxScope(r *http.Request, tx *sql.Tx, m entityMembership) (int64, error) {
	outlet, err := pathID(r, "outlet")
	if err != nil {
		return 0, err
	}
	if !inboxPermission(m.role, "invoice") {
		return 0, forbiddenRole
	}
	return outlet, authorizedIntakeOutlet(tx, m, outlet)
}

// Only the submitter and branch reviewers can see a file. A payment receipt
// always requires the separate supplier-payment permission.
const inboxFrom = ` FROM staff_inbox i JOIN outlets o ON o.record_id=i.outlet
 JOIN memberships m ON m.record_id=i.member
 WHERE o.id=$1 AND i.payload IS NOT NULL AND i.received>$2
 AND (m.id=$3 OR $4) AND (i.kind='invoice' OR $5)`

func inboxParams(outlet int64, m entityMembership) []any {
	return []any{outlet, time.Now().Add(-inboxTTL).Unix(), m.id, slices.Contains(capabilities[m.role], "review_documents"), inboxPermission(m.role, "receipt")}
}

func (a *app) inboxList(r *http.Request, tx *sql.Tx, m entityMembership, _ []byte) (int, any, error) {
	outlet, err := inboxScope(r, tx, m)
	if err != nil {
		return 0, nil, err
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT m.record_id,coalesce(c.handle,u.username),coalesce(s.email,''),coalesce(s.phone,''),coalesce(s.linked,false),coalesce(s.suspended,false),
 CASE WHEN m.id=$2 THEN coalesce(s.alias,'') ELSE '' END,m.id=$2,
 NOT (m.active AND u.active AND NOT u.superuser AND NOT u.staff
 AND (c.user_id IS NULL OR c.status='active' AND c.entity_id=o.entity_id)
 AND m.role IN ('administration','accounting','purchasing'))
 FROM outlet_grants g JOIN outlets o ON o.id=g.outlet_id JOIN memberships m ON m.id=g.membership_id AND m.entity_id=o.entity_id
 JOIN users u ON u.id=m.user_id LEFT JOIN organization_employees c ON c.user_id=u.id
 LEFT JOIN staff_channels s ON s.member=m.record_id AND s.outlet=o.record_id
 WHERE o.id=$1 AND (m.id=$2 OR $3) AND (($3 AND s.id IS NOT NULL) OR (m.active AND u.active AND NOT u.superuser AND NOT u.staff
 AND (c.user_id IS NULL OR c.status='active' AND c.entity_id=o.entity_id)
 AND m.role IN ('administration','accounting','purchasing'))) ORDER BY 2`, outlet, m.id, m.role == "administration")
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	members := []inboxMember{}
	for rows.Next() {
		var v inboxMember
		if err = rows.Scan(&v.ID, &v.Name, &v.Email, &v.Phone, &v.Linked, &v.Suspended, &v.Alias, &v.Self, &v.RevokeOnly); err != nil {
			return 0, nil, err
		}
		if !v.Suspended && v.Alias != "" && v.Email != "" && a.mailDomain != "" {
			v.Alias += "@" + a.mailDomain
		} else {
			v.Alias = ""
		}
		members = append(members, v)
	}
	if err = rows.Err(); err != nil {
		return 0, nil, err
	}
	var total int
	files, err := tx.QueryContext(r.Context(), "SELECT i.id,i.source,i.kind,i.mime,i.received,i.duplicate,i.conflict,count(*) OVER()"+inboxFrom+" ORDER BY i.received,i.id LIMIT 100", inboxParams(outlet, m)...)
	if err != nil {
		return 0, nil, err
	}
	defer files.Close()
	items := []inboxItem{}
	for files.Next() {
		var item inboxItem
		if err = files.Scan(&item.ID, &item.Source, &item.Kind, &item.MIME, &item.Received, &item.Duplicate, &item.Conflict, &total); err != nil {
			return 0, nil, err
		}
		items = append(items, item)
	}
	var outletUUID string
	if err = files.Err(); err != nil {
		return 0, nil, err
	}
	if err = tx.QueryRow("SELECT record_id FROM outlets WHERE id=$1", outlet).Scan(&outletUUID); err != nil {
		return 0, nil, err
	}
	var blocked int64
	if m.role == "administration" {
		if err = tx.QueryRow("SELECT coalesce(max(received),0) FROM staff_quarantine WHERE outlet=$1 AND received>$2", outletUUID, time.Now().Add(-inboxTTL).Unix()).Scan(&blocked); err != nil {
			return 0, nil, err
		}
	}
	return 200, map[string]any{"blocked": blocked, "members": members, "items": items, "total": total, "receipts": inboxPermission(m.role, "receipt"), "email_ready": a.mailDomain != "", "whatsapp_ready": a.staffNumbers[outletUUID], "admin": m.role == "administration", "review": slices.Contains(capabilities[m.role], "review_documents")}, nil
}

func inboxManage(r *http.Request, tx *sql.Tx, m entityMembership, body []byte) (int, any, error) {
	outlet, err := inboxScope(r, tx, m)
	if err != nil {
		return 0, nil, err
	}
	var in struct {
		Member, Phone, Email      string
		Revoke, Suspend, Verified bool
	}
	if decodeJSON(body, &in) != nil || canonicalRecordUUID(in.Member) == "" {
		return 0, nil, badInput
	}
	if err = lockPostgresOutlet(r.Context(), tx, outlet); err != nil {
		return 0, nil, err
	}
	if in.Revoke {
		_, err = tx.Exec("DELETE FROM staff_channels WHERE member=$1 AND outlet=(SELECT record_id FROM outlets WHERE id=$2)", in.Member, outlet)
		return 200, true, err
	}
	if in.Suspend {
		_, err = tx.Exec(`UPDATE staff_channels SET suspended=true,linked=false,challenge=NULL,expires=0,changed_by=(SELECT record_id FROM users WHERE id=$3),changed_at=$4 WHERE member=$1 AND outlet=(SELECT record_id FROM outlets WHERE id=$2)`, in.Member, outlet, m.userID, time.Now().Unix())
		return 200, true, err
	}
	if !in.Verified {
		return 0, nil, badInput
	}
	var oid, actor string
	err = tx.QueryRow(`SELECT o.record_id,u.record_id FROM outlet_grants g JOIN outlets o ON o.id=g.outlet_id
 JOIN memberships m ON m.id=g.membership_id AND m.entity_id=o.entity_id JOIN users t ON t.id=m.user_id
 LEFT JOIN organization_employees c ON c.user_id=t.id JOIN users u ON u.id=$3
 WHERE o.id=$1 AND m.record_id=$2 AND o.active AND m.active AND t.active AND NOT t.staff AND NOT t.superuser
 AND (c.user_id IS NULL OR c.status='active' AND c.entity_id=o.entity_id)
 AND m.role IN ('administration','accounting','purchasing')`, outlet, in.Member, m.userID).Scan(&oid, &actor)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, missingOutlet
	}
	if err != nil {
		return 0, nil, err
	}
	if in.Phone != "" {
		phone, ok := normalizeReservationPhone(in.Phone)
		if !ok {
			return 0, nil, badInput
		}
		in.Phone = phone
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email != "" {
		addr, e := mail.ParseAddress(in.Email)
		if e != nil || addr.Address != in.Email || len(in.Email) > 254 {
			return 0, nil, badInput
		}
	}
	if in.Phone == "" && in.Email == "" {
		return 0, nil, badInput
	}
	var alias [20]byte
	rand.Read(alias[:])
	now := time.Now()
	_, err = tx.Exec(`INSERT INTO staff_channels(id,member,outlet,email,alias,phone,changed_by,changed_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(member,outlet) DO UPDATE SET id=excluded.id,email=excluded.email,alias=excluded.alias,phone=excluded.phone,suspended=false,linked=false,challenge=null,expires=0,changed_by=excluded.changed_by,changed_at=excluded.changed_at`, newRecordUUIDv7(now), in.Member, oid, in.Email, hex.EncodeToString(alias[:]), in.Phone, actor, now.Unix())
	if err != nil {
		return 0, nil, problem{409, "No se pudo vincular. Verificá que el número y el correo no estén asignados a otra persona."}
	}
	return 200, true, nil
}

func inboxAction(r *http.Request, tx *sql.Tx, m entityMembership, body []byte) (int, any, error) {
	outlet, err := inboxScope(r, tx, m)
	if err != nil {
		return 0, nil, err
	}
	var in struct{ Action, ID string }
	if decodeJSON(body, &in) != nil {
		return 0, nil, badInput
	}
	if err = lockPostgresEntity(r.Context(), tx, m.ID); err != nil {
		return 0, nil, err
	}
	m, err = scopedMembership(tx, m.userID, m.ID, "read_business_data")
	if err != nil {
		return 0, nil, err
	}
	if _, err = inboxScope(r, tx, m); err != nil {
		return 0, nil, err
	}
	if in.Action == "pair" {
		var code [16]byte
		rand.Read(code[:])
		text := hex.EncodeToString(code[:])
		sum := sha256.Sum256([]byte(text))
		res, e := tx.Exec(`UPDATE staff_channels s SET challenge=$3,expires=$4 FROM outlet_grants g WHERE g.outlet_id=$1 AND g.membership_id=$2 AND s.outlet=g.outlet_record_id AND s.member=g.membership_record_id AND phone<>'' AND NOT suspended AND NOT linked`, outlet, m.id, sum[:], time.Now().Add(10*time.Minute).Unix())
		if e != nil {
			return 0, nil, e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return 0, nil, badInput
		}
		return 200, map[string]string{"code": text}, nil
	}
	if in.Action != "review" || canonicalRecordUUID(in.ID) == "" || !slices.Contains(capabilities[m.role], "review_documents") {
		return 0, nil, forbiddenRole
	}
	args := append(inboxParams(outlet, m), in.ID, m.userID, time.Now().Unix())
	res, err := tx.Exec(`UPDATE staff_inbox SET payload=NULL,reviewed_by=(SELECT record_id FROM users WHERE id=$7),reviewed_at=$8 WHERE id=$6 AND id IN (SELECT i.id`+inboxFrom+")", args...)
	if err != nil {
		return 0, nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, nil, missingIntake
	}
	return 200, true, nil
}

func (a *app) inboxDownload(w http.ResponseWriter, r *http.Request, u user) error {
	eid, err := pathID(r, "entity")
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	m, err := scopedMembership(tx, u.id, eid, "download_attachments")
	if err != nil {
		return err
	}
	outlet, err := inboxScope(r, tx, m)
	if err != nil {
		return err
	}
	id := canonicalRecordUUID(r.PathValue("file"))
	if id == "" {
		return missingIntake
	}
	var data []byte
	var mime string
	err = tx.QueryRow("SELECT i.mime,i.payload"+inboxFrom+" AND i.id=$6", append(inboxParams(outlet, m), id)...).Scan(&mime, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return missingIntake
	}
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if r.URL.Query().Get("suggestions") == "1" {
		tx.Rollback()
		release, e := admitRequestWork(w, &a.privateImageWork, privateImageConcurrency)
		if e != nil {
			return e
		}
		defer release()
		jsonResponse(w, 200, staffRead(r.Context(), staffFile{mime, data}))
		return nil
	}
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, err = w.Write(data)
	return err
}

func mcpInbox(r *http.Request, tx *sql.Tx, s mcpTokenScope) (any, error) {
	outlet, err := mcpWorkspaceOutlet(r, tx, s)
	if err != nil {
		return nil, err
	}
	if !inboxPermission(s.role, "invoice") {
		return nil, forbiddenRole
	}
	if r.URL.RawQuery != "" {
		return nil, badInput
	}
	var result mcpclient.StaffInbox
	result.HandoffURL = mcpclient.InboxURL(s.ID, outlet)
	result.CanManage = s.role == "administration"
	err = tx.QueryRowContext(r.Context(), "SELECT count(*)"+inboxFrom, inboxParams(outlet, s.entityMembership)...).Scan(&result.Pending)
	return result, err
}

func (a *app) sweepInbox(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if _, err := a.db.ExecContext(ctx, "DELETE FROM whatsapp_events WHERE sent_at<$1", time.Now().Add(-24*time.Hour).Unix()); err != nil && ctx.Err() == nil {
			log.Print("WhatsApp event cleanup failed")
		}
		if _, err := a.db.ExecContext(ctx, "DELETE FROM staff_quarantine WHERE received <= $1", time.Now().Add(-inboxTTL).Unix()); err != nil && ctx.Err() == nil {
			log.Print("staff quarantine cleanup failed")
		}
		if _, err := a.db.ExecContext(ctx, "DELETE FROM staff_inbox WHERE received <= $1", time.Now().Add(-inboxTTL).Unix()); err != nil && ctx.Err() == nil {
			log.Print("staff inbox cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
