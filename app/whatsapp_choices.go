package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
)

// The persisted selection belongs to one chat. Each reply replaces the
// previous offer, including when the guest asks for the same menu again.
func (b *whatsappBot) choiceID(event, action string) string {
	return "choice." + action + "." + hex.EncodeToString(b.digest("choice", event+"."+action)[:16])
}

func (b *whatsappBot) offeredStep(ctx context.Context, catalog reservationConciergeCatalog, branch publishedReservationBranch, text, selection string, ai aiTurn, opts whatsappOptions) (string, string, error) {
	event, now := ai.event, ai.now
	revision := hex.EncodeToString(b.digest("menu", fmt.Sprint(branch.Revision, "/", opts.Revision, "/", b.openAIKey != "", "/", b.ziggy != nil, "/", opts.Contacts))[:16])
	prefix, step, bound := strings.Cut(selection, "|")
	old := strings.Fields(prefix)
	stale := false
	if bound && len(old) == 3 {
		expires, _ := strconv.ParseInt(old[2], 10, 64)
		if strings.HasPrefix(text, "choice.") {
			parts := strings.Split(text, ".")
			if len(parts) != 3 || b.choiceID(old[1], parts[1]) != text {
				stale = true
			} else {
				text = parts[1]
			}
		}
		_, numberErr := strconv.Atoi(text)
		if (numberErr == nil || text == "more") && (old[0] != revision || expires <= now.Unix()) {
			stale = true
		}
		if old[0] != revision || expires <= now.Unix() {
			step = ""
		}
	} else {
		step = selection
		n, err := strconv.Atoi(text)
		stale = strings.HasPrefix(text, "choice.") || err == nil && n >= 3 && len(opts.Contacts) > 0
	}
	if stale {
		text, step = "menú", ""
	}
	if text == "0" {
		return "Dejo la conversación en manos del equipo. Para volver al asistente, escribí bot.", "human", nil
	}
	bind := func(next string) string {
		return fmt.Sprintf("%s %s %d|%s", revision, event, now.Add(30*time.Minute).Unix(), next)
	}
	if text == "more" {
		fields := strings.Fields(step)
		if len(fields) > 13 && fields[3] == "slots" {
			return slotChoices(fields[4:], 8), bind(step), nil
		}
	}
	reply, next, err := b.chatStep(ctx, catalog, b.cfg.Venue, branch, text, step, ai, opts.Contacts)
	if next == "menu" {
		return reply, "menu|" + bind(""), err
	}
	if err != nil || next == "human" {
		return reply, next, err
	}
	if stale {
		reply = "Cambió o venció la opción. Elegí de nuevo.\n" + reply
	}
	return reply, bind(next), nil
}

func slotChoices(clocks []string, start int) string {
	var out strings.Builder
	for i := start; i < len(clocks); i++ {
		fmt.Fprintf(&out, "\n%d · %s", i+1, clocks[i])
	}
	return out.String()
}

// Keep every numbered option in the body. Meta accepts at most ten rows.
func (b *whatsappBot) choiceList(event, body string) *publicwhatsapp.List {
	if len([]rune(body)) > 1024 || (!strings.HasSuffix(body, staffHint) && !strings.Contains(body, welcome)) {
		return nil
	}
	list := &publicwhatsapp.List{Type: "list"}
	list.Body.Text = body
	list.Action.Button = "Elegir opción"
	var rows []publicwhatsapp.Row
	add := func(action, title string) {
		row := publicwhatsapp.Row{ID: b.choiceID(event, action), Title: title}
		if len([]rune(title)) > 24 {
			row.Title = "Opción " + action
			row.Description = title
		}
		rows = append(rows, row)
	}
	menu := strings.Contains(body, welcome)
	for _, line := range strings.Split(body, "\n") {
		action, title, ok := strings.Cut(line, " · ")
		n, err := strconv.Atoi(action)
		if !ok || err != nil || n < 1 || n > 12 || len([]rune(line)) > 72 {
			continue
		}
		if !menu && !strings.Contains(body, dayPrompt) && !strings.Contains(title, ":") {
			continue
		}
		add(action, line)
	}
	if len(rows) > 9 {
		if menu {
			rows = append(rows[:1], rows[len(rows)-8:]...)
		} else {
			rows = rows[:8]
			add("more", "Más horarios")
		}
	}
	add("0", "Hablar con una persona")
	list.Action.Sections = []publicwhatsapp.Section{{Rows: rows}}
	return list
}
