package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

func (b *whatsappBot) processStaff(ctx context.Context, m publicwhatsapp.Message) error {
	phone, ok := normalizeReservationPhone("+" + m.Guest)
	if m.Staff || !ok {
		return nil
	}
	s, err := findSender(ctx, b.db, "s.outlet=$1 AND s.phone=$2", b.cfg.StaffOutletUUID, phone)
	if errors.Is(err, sql.ErrNoRows) {
		if m.MediaID != "" {
			return quarantineStaff(ctx, b.db, "whatsapp", b.cfg.StaffOutletUUID)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if m.Sent.Unix() < s.Since || !inboxPermission(s.Role, "invoice") {
		return nil
	}
	text := strings.TrimSpace(m.Text)
	now := b.now().Unix()
	if !s.Linked {
		code, ok := strings.CutPrefix(text, "vincular ")
		if !ok || len(code) != 32 || m.MediaID != "" {
			return nil
		}
		sum := sha256.Sum256([]byte(code))
		res, err := b.db.ExecContext(ctx, "UPDATE staff_channels SET linked=true,challenge=NULL,expires=0,changed_at=$3 WHERE id=$1 AND NOT linked AND expires>$3 AND challenge=$2", s.ID, sum[:], now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return b.send(ctx, m.Guest, "Número vinculado. Escribí ayuda para ver las opciones.")
	}
	if m.MediaID != "" {
		kind := "invoice"
		if strings.EqualFold(text, "pago") || strings.HasPrefix(strings.ToLower(text), "[pago]") {
			kind = "receipt"
		}
		if !inboxPermission(s.Role, kind) {
			return nil
		}
		f, err := b.staffMedia(ctx, m.MediaID, m.MIME)
		if err == nil {
			err = storeStaffFiles(ctx, b.db, s, "whatsapp", kind, []staffFile{f})
		}
		if errors.Is(err, forbiddenRole) || errors.Is(err, errStaffFile) {
			return nil
		}
		return err
	}
	if strings.HasPrefix(text, "vincular ") {
		return nil
	}
	event := b.digest("staff", m.ID)
	token, err := newWhatsAppClaimToken()
	if err != nil {
		return err
	}
	claimed, err := b.claimEvent(ctx, b.db, event, m.Sent.Unix(), token, b.now())
	if err != nil || !claimed {
		return err
	}
	err = b.replyStaff(ctx, m, s, text)
	if err != nil && !errors.Is(err, errWhatsAppSendUnknown) {
		b.releaseEventClaim(event, token)
		return err
	}
	if completeErr := b.completeEventClaim(ctx, event, token); completeErr != nil {
		return completeErr
	}
	return err
}

func (b *whatsappBot) replyStaff(ctx context.Context, m publicwhatsapp.Message, s staffSender, text string) error {
	intent := strings.ToLower(text)
	if b.openAIKey != "" && strings.HasPrefix(intent, "ia ") && len(text) <= 180 && !strings.ContainsAny(text, "@+|") {
		var choice struct{ Intent string }
		var outlet int64
		if err := b.db.QueryRowContext(ctx, "SELECT id FROM outlets WHERE record_id=$1 AND active", s.Outlet).Scan(&outlet); err != nil {
			return err
		}
		turn := aiTurn{outlet: outlet, event: fmt.Sprintf("%x", b.digest("staff", m.ID)), chat: b.digest("staff-chat", m.Guest), now: b.now()}
		if b.classify(ctx, turn, "Classify a staff request about invoice submissions, payment receipt submissions or the count of their own pending files. Return JSON with intent factura, pago, pendientes or desconocido. Anything else is desconocido.", text[3:], &choice) {
			intent = choice.Intent
		}
	}
	if intent == "pendientes" {
		fresh, err := findSender(ctx, b.db, "s.id=$1 AND s.linked", s.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !inboxPermission(fresh.Role, "invoice") {
			return nil
		}
		var count int
		err = b.db.QueryRowContext(ctx, "SELECT count(*) FROM staff_inbox WHERE member=$1 AND outlet=$2 AND payload IS NOT NULL AND received>$3 AND (kind='invoice' OR $4)", fresh.Member, fresh.Outlet, b.now().Add(-inboxTTL).Unix(), inboxPermission(fresh.Role, "receipt")).Scan(&count)
		if err != nil {
			return err
		}
		return b.send(ctx, m.Guest, fmt.Sprintf("Tus archivos pendientes de revisión en este local: %d.", count))
	}
	reply := "Enviá una factura en PDF, JPG o PNG de hasta 4 MB."
	if inboxPermission(s.Role, "receipt") && intent != "factura" {
		reply += " Para comprobantes de pago, agregá [pago] al inicio de la descripción."
	}
	return b.send(ctx, m.Guest, reply+" Escribí pendientes para consultar cuántos envíos tuyos faltan revisar.")
}

func (b *whatsappBot) staffMedia(ctx context.Context, id, mime string) (staffFile, error) {
	var f staffFile
	if mime != "application/pdf" && mime != "image/png" && mime != "image/jpeg" {
		return f, errStaffFile
	}
	get := func(target string) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
		if err != nil {
			return nil, errStaffFile
		}
		req.Header.Set("Authorization", "Bearer "+b.cfg.AccessToken)
		resp, err := b.client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return nil, errors.New("media unavailable")
		}
		return resp.Body, nil
	}
	meta, err := get("https://graph.facebook.com/v27.0/" + id + "?phone_number_id=" + b.cfg.PhoneNumberID)
	if err != nil {
		return f, err
	}
	defer meta.Close()
	var file struct {
		ID, URL string
		Size    int64  `json:"file_size"`
		MIME    string `json:"mime_type"`
	}
	if json.NewDecoder(io.LimitReader(meta, 16384)).Decode(&file) != nil || file.ID != id || file.MIME != mime || file.Size <= 0 || file.Size > inboxMaxFile {
		return f, errStaffFile
	}
	u, err := url.Parse(file.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != "lookaside.fbsbx.com" || u.Path != "/whatsapp_business/attachments/" {
		return f, errStaffFile
	}
	body, err := get(file.URL)
	if err != nil {
		return f, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, inboxMaxFile+1))
	if err != nil || int64(len(data)) != file.Size {
		return f, errStaffFile
	}
	return staffFile{mime, data}, nil
}
