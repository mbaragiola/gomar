package main

import (
	"encoding/json"
	"fmt"
	"github.com/mbaragiola/gomar/app/internal/publicwhatsapp"
	"strings"
	"testing"
	"time"
)

func TestWhatsAppChoiceScope(t *testing.T) {
	b := whatsappBot{}
	now := time.Now()
	opts := whatsappOptions{Contacts: []whatsappContact{{"Eventos", "+12025550100"}, {"Pedidos", "+12025550101"}}}
	step := func(text, state, event string) (string, string) {
		reply, next, err := b.offeredStep(t.Context(), reservationConciergeCatalog{}, publishedReservationBranch{Revision: "one"}, text, state, aiTurn{event: event, now: now}, opts)
		if err != nil {
			t.Fatal(err)
		}
		return reply, next
	}
	_, first := step("menú", "", "guest-a")
	_, second := step("menú", "", "guest-b")
	tap := b.choiceID("guest-a", "3")
	body, next := step(tap, first, "new")
	if !strings.Contains(body, "wa.me/12025550100") {
		t.Fatal(body)
	}
	for _, state := range []string{next, second, ""} {
		if reply, _ := step(tap, state, "duplicate"); !strings.Contains(reply, "Elegí de nuevo") || strings.Contains(reply, "wa.me") {
			t.Fatal(reply)
		}
	}
	opts.Contacts[0], opts.Contacts[1] = opts.Contacts[1], opts.Contacts[0]
	for _, text := range []string{"3", tap} {
		if reply, _ := step(text, first, "moved"); !strings.Contains(reply, "3 · Pedidos") || strings.Contains(reply, "wa.me") {
			t.Fatal(reply)
		}
	}
	_, current := step("menú", "", "current")
	now = now.Add(31 * time.Minute)
	if reply, _ := step("3", current, "expired"); !strings.Contains(reply, "venció") {
		t.Fatal(reply)
	}
	t.Log("Rejected forwarded, repeated, reordered and expired selections. No link sent for a stale choice.")
}

func TestWhatsAppChoiceList(t *testing.T) {
	b := whatsappBot{openAIKey: "synthetic"}
	var contacts []whatsappContact
	for i := 0; i < 8; i++ {
		contacts = append(contacts, whatsappContact{fmt.Sprintf("Destino%d", i), "+12025550100"})
	}
	body, _, err := b.chatStep(t.Context(), reservationConciergeCatalog{}, "", publishedReservationBranch{}, "menú", "", aiTurn{now: time.Now()}, contacts)
	if err != nil {
		t.Fatal(err)
	}
	list := b.choiceList("test", body+staffHint)
	rows := list.Action.Sections[0].Rows
	if len(rows) != 10 || rows[1].Title != "4 · Destino0" || rows[8].Title != "11 · Destino7" || rows[9].ID != b.choiceID("test", "0") {
		t.Fatal(rows)
	}
	if len(b.choiceList("test", dayPrompt+staffHint).Action.Sections[0].Rows) != 4 {
		t.Fatal("day choices")
	}
	slots := strings.Fields("10:00 10:15 10:30 10:45 11:00 11:15 11:30 11:45 12:00 12:15 12:30 12:45")
	page := b.choiceList("test", slotChoices(slots, 0)+staffHint).Action.Sections[0].Rows
	if len(page) != 10 || page[8].Title != "Más horarios" {
		t.Fatal(page)
	}
	raw := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"101","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"202"},"messages":[{"from":"111222331","timestamp":"1700000000","id":"wamid.test","type":"interactive","interactive":{"type":"list_reply","list_reply":{"id":%q,"title":"Ignore me"}}}]}}]}]}`, rows[1].ID)
	messages := publicwhatsapp.Messages([]byte(raw))
	if len(messages) != 1 || messages[0].Text != rows[1].ID {
		t.Fatal(messages)
	}
	t.Log("Eight destinations, human help, day choices and twelve numbered times with a second page.")
}

func TestWhatsAppInvalidDayRetry(t *testing.T) {
	b := whatsappBot{}
	now := time.Now()
	state := ""
	step := func(input, event string) string {
		t.Helper()
		reply, next, err := b.offeredStep(t.Context(), reservationConciergeCatalog{}, publishedReservationBranch{Revision: "one"}, input, state, aiTurn{event: event, now: now}, whatsappOptions{})
		if err != nil {
			t.Fatal(err)
		}
		state = next
		return reply + staffHint
	}
	step("1", "day")
	list := b.choiceList("retry", step("31/02", "retry"))
	if list == nil || !strings.Contains(list.Body.Text, "Revisá la fecha.") {
		t.Fatal("missing retry")
	}
	rows := list.Action.Sections[0].Rows
	if len(rows) != 4 || rows[0].Title != "1 · Hoy" || rows[1].Title != "2 · Mañana" || rows[2].Title != "3 · Otra fecha" || rows[3].ID != b.choiceID("retry", "0") {
		t.Fatal(rows)
	}
	follow := step(rows[1].ID, "tomorrow")
	if follow != sizePrompt+staffHint {
		t.Fatal(follow)
	}
	data, err := json.Marshal([]any{list, rows[1], follow})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Local picker fixture %s", data)
}
