package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/mail"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

const inboxMaxFile = 4 << 20

var errStaffFile = errors.New("unsupported staff attachment")

type staffFile struct {
	mime string
	body []byte
}

func checkStaffFile(f staffFile) bool {
	if len(f.body) == 0 || len(f.body) > inboxMaxFile {
		return false
	}
	if f.mime == "application/pdf" {
		return validReservationPDF(f.body)
	}
	if f.mime != "image/png" && f.mime != "image/jpeg" || http.DetectContentType(f.body) != f.mime {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(f.body))
	return err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 20000000/cfg.Height
}

// Decode attachments only. Do not follow URLs, read quoted senders, execute
// instructions in PDFs or retain the body of a forwarded message.
func staffParts(h textproto.MIMEHeader, r io.Reader, depth int, files *[]staffFile) error {
	if depth > 5 {
		return errStaffFile
	}
	if h.Get("Content-Type") == "" {
		return nil
	}
	typ, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		return errStaffFile
	}
	if strings.HasPrefix(typ, "multipart/") {
		reader := multipart.NewReader(r, params["boundary"])
		for i := 0; i < 50; i++ {
			part, err := reader.NextPart()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return errStaffFile
			}
			if err = staffParts(part.Header, part, depth+1, files); err != nil {
				return err
			}
		}
		return errStaffFile
	}
	disposition, _, _ := mime.ParseMediaType(h.Get("Content-Disposition"))
	if typ != "application/pdf" && !(disposition == "attachment" && (typ == "image/jpeg" || typ == "image/png")) {
		return nil
	}
	if len(*files) >= 8 {
		return errStaffFile
	}
	if strings.EqualFold(h.Get("Content-Transfer-Encoding"), "base64") {
		r = base64.NewDecoder(base64.StdEncoding, r)
	}
	data, err := io.ReadAll(io.LimitReader(r, inboxMaxFile+1))
	f := staffFile{typ, data}
	if err != nil || !checkStaffFile(f) {
		return errStaffFile
	}
	*files = append(*files, f)
	return nil
}

type staffSender struct {
	ID, Member, Outlet, Role string
	Linked                   bool
	Since                    int64
}

const senderFrom = `SELECT s.id,s.member,s.outlet,m.role,s.linked,s.changed_at FROM staff_channels s
 JOIN memberships m ON m.record_id=s.member AND m.active
 JOIN users u ON u.id=m.user_id AND u.active AND NOT u.staff AND NOT u.superuser
 JOIN entities e ON e.id=m.entity_id AND e.active
 JOIN outlets o ON o.entity_id=e.id AND o.active AND o.record_id=s.outlet
 JOIN outlet_grants g ON g.membership_record_id=m.record_id AND g.outlet_record_id=o.record_id
 LEFT JOIN organization_employees c ON c.user_id=u.id
 WHERE NOT s.suspended AND (c.user_id IS NULL OR c.status='active' AND c.entity_id=e.id) AND `

func findSender(ctx context.Context, q sqlQueryRower, where string, args ...any) (staffSender, error) {
	var s staffSender
	err := q.QueryRowContext(ctx, senderFrom+where, args...).Scan(&s.ID, &s.Member, &s.Outlet, &s.Role, &s.Linked, &s.Since)
	return s, err
}

func storeStaffFiles(ctx context.Context, db *sql.DB, s staffSender, source, kind string, files []staffFile) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	fresh, err := findSender(ctx, tx, "s.id=$1 FOR UPDATE OF s FOR SHARE OF m,u,e,o,g", s.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return forbiddenRole
	}
	if err != nil {
		return err
	}
	if !inboxPermission(fresh.Role, kind) || source == "whatsapp" && !fresh.Linked || len(files) == 0 {
		return forbiddenRole
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM staff_inbox WHERE outlet=$1 AND member=$2 AND received>$3", fresh.Outlet, fresh.Member, time.Now().Add(-inboxTTL).Unix()).Scan(&count); err != nil {
		return err
	}
	for _, f := range files {
		if !checkStaffFile(f) {
			return errStaffFile
		}
		sum := sha256.Sum256(f.body)
		now := time.Now()
		result, e := tx.ExecContext(ctx, `INSERT INTO staff_inbox(id,member,outlet,source,digest,kind,mime,payload,received)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(outlet,digest) DO NOTHING`, newRecordUUIDv7(now), fresh.Member, fresh.Outlet, source, sum[:], kind, f.mime, f.body, now.Unix())
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n > 0 {
			count++
		} else {
			result, e = tx.ExecContext(ctx, `UPDATE staff_inbox SET duplicate=true, conflict=conflict OR kind<>$3
                WHERE outlet=$1 AND digest=$2 AND payload IS NOT NULL AND received>$4`, fresh.Outlet, sum[:], kind, now.Add(-inboxTTL).Unix())
			if e != nil {
				return e
			}
			if n, _ := result.RowsAffected(); n == 0 {
				return errStaffFile
			}
		}
		if count > 100 {
			return errStaffFile
		}
	}
	return tx.Commit()
}

// Record only the channel and time. An unassigned destination has no
// authorized reviewer and cannot create a record.
func quarantineStaff(ctx context.Context, db *sql.DB, source, destination string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO staff_quarantine(outlet,source,received)
 SELECT DISTINCT outlet,$1::text,$3::bigint FROM staff_channels
 WHERE ($1='email' AND alias=$2) OR ($1='whatsapp' AND outlet::text=$2)
 ON CONFLICT(outlet,source) DO UPDATE SET received=excluded.received`, source, destination, time.Now().Unix())
	return err
}

// Only a trusted receiving relay can submit a raw message. The personal
// destination is deposit-only, even when the sender address matches.
func (a *app) staffMail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	to, stamp := r.Header.Get("X-Inbox-To"), r.Header.Get("X-Inbox-Time")
	alias, domain, _ := strings.Cut(to, "@")
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	now := time.Now().Unix()
	if r.Method != "POST" || a.mailDomain == "" || len(a.mailKey) < 32 || domain != a.mailDomain || len(alias) != 40 || err != nil || seconds < now-300 || seconds > now+60 {
		w.WriteHeader(403)
		return
	}
	release, err := admitRequestWork(w, &a.privateImageWork, privateImageConcurrency)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer release()
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 12<<20))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	mac := hmac.New(sha256.New, []byte(a.mailKey))
	io.WriteString(mac, stamp+"\n"+to+"\n")
	mac.Write(raw)
	if !hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(r.Header.Get("X-Inbox-Signature"))) {
		w.WriteHeader(403)
		return
	}
	block := func(status int) {
		if quarantineStaff(r.Context(), a.db, "email", alias) != nil {
			status = 503
		}
		w.WriteHeader(status)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil || len(msg.Header["From"]) != 1 {
		block(422)
		return
	}
	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil {
		block(422)
		return
	}
	sender, err := findSender(r.Context(), a.db, "s.alias=$1 AND s.email=$2", alias, strings.ToLower(from.Address))
	if errors.Is(err, sql.ErrNoRows) {
		block(403)
		return
	}
	if err != nil {
		w.WriteHeader(503)
		return
	}
	kind := "invoice"
	subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(subject)), "[pago]") {
		kind = "receipt"
	}
	if !inboxPermission(sender.Role, kind) {
		w.WriteHeader(403)
		return
	}
	var files []staffFile
	if staffParts(textproto.MIMEHeader(msg.Header), msg.Body, 0, &files) != nil || len(files) == 0 {
		w.WriteHeader(422)
		return
	}
	err = storeStaffFiles(r.Context(), a.db, sender, "email", kind, files)
	switch err {
	case nil:
		w.WriteHeader(204)
	case errStaffFile:
		w.WriteHeader(422)
	case forbiddenRole:
		w.WriteHeader(403)
	default:
		w.WriteHeader(503)
	}
}
