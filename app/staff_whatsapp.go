package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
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
		if errors.Is(err, forbiddenRole) {
			return nil
		}
		if errors.Is(err, errStaffFile) {
			return b.send(ctx, m.Guest, "No se pudo recibir. Revisá el formato, el tamaño y el límite de envíos.")
		}
		if err != nil {
			return err
		}
		return b.send(ctx, m.Guest, "Archivo recibido para revisión. No se registraron compras ni pagos.")
	}
	if strings.HasPrefix(text, "vincular ") {
		return nil
	}
	res, err := b.db.ExecContext(ctx, "INSERT INTO whatsapp_events VALUES($1,$2) ON CONFLICT DO NOTHING", b.digest("staff", m.ID), m.Sent.Unix())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	intent := strings.ToLower(text)
	if b.openAIKey != "" && strings.HasPrefix(intent, "ia ") && len(text) <= 180 && !strings.ContainsAny(text, "@+|") {
		var choice struct{ Intent string }
		if b.classify(ctx, "Classify a staff request for help with invoice or payment receipt submission. Return JSON with intent factura, pago or desconocido. Anything else is desconocido.", text[3:], &choice) {
			intent = choice.Intent
		}
	}
	reply := "Enviá una factura en PDF, JPG o PNG de hasta 4 MB."
	if inboxPermission(s.Role, "receipt") && intent != "factura" {
		reply += " Para comprobantes de pago, agregá [pago] al inicio de la descripción."
	}
	return b.send(ctx, m.Guest, reply)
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
