package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestZiggyProfileScope(t *testing.T) {
	c := whatsappConfig{Business: "test", Branch: "centro", Venue: "sur", ZiggyFile: t.TempDir() + "/profile", OpenAIKeyFile: "key"}
	for _, bad := range []string{`{"business":"test","branch":"other","venue":"sur"}`, `{"business":"test","branch":"centro","venue":"sur","facts":{"key":"no"}}`} {
		if err := os.WriteFile(c.ZiggyFile, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadZiggy(c); err == nil {
			t.Fatal("invalid profile")
		}
	}
}

func TestZiggyBinary(t *testing.T) {
	if os.Getenv("GOMAR_ZIGGY_TEST") != "1" {
		t.Skip("run scripts/test-ziggy.sh with the packaged Zig binary")
	}
	c := whatsappConfig{Business: "test", Branch: "centro", Venue: "sur", ZiggyFile: t.TempDir() + "/profile", OpenAIKeyFile: "key"}
	if err := os.WriteFile(c.ZiggyFile, []byte(`{"business":"test","branch":"centro","venue":"sur","facts":{"seating":"Hay patio.","address":"Calle Uno" }}`), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := loadZiggy(c)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	response := `{"choices":[{"message":{"content":"{\"intent\":\"availability\",\"date\":\"2030-11-20\",\"people\":4}"}}]}`
	b := whatsappBot{ziggy: a, openAIKey: "sk-test", client: &http.Client{Transport: whatsappTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer sk-test" || strings.Contains(string(body), "Calle Uno") || !strings.Contains(string(body), "mañana para cuatro") {
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}}
	ask := func(q string) ziggyResult { return b.ziggyReply(context.Background(), q, time.Now()) }
	if got := ask("¿Hay patio?"); got.Action != "answer" || got.Text != "Hay patio." {
		t.Fatal(got)
	}
	for _, q := range []string{"Soy diabético, qué puedo comer", "Tengo anafilaxia, ¿hay menú vegano?", "Soy celíaca +54", "Alergia " + strings.Repeat("x", 190)} {
		if ask(q).Action != "human" {
			t.Fatal("expected local handoff")
		}
	}
	if ask("Alergia al maní").Action != "human" || ask("Dame una receta").Action != "refuse" || ask("veganas").Action != "human" || calls != 0 {
		t.Fatal("wrong local action")
	}
	if got := ask("mañana para cuatro"); got.Action != "availability" || got.People != 4 || got.Text != "2030-11-20" || calls != 1 {
		t.Fatal(got, calls)
	}
	response = `{"choices":[{"message":{"content":"{\"intent\":\"book_and_pay\"}"}}]}`
	if got := ask("mañana para cuatro"); got.Action != "refuse" || calls != 2 {
		t.Fatal(got)
	}

	b.client.Transport = whatsappTransport(func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })
	if ask("mañana para cuatro").Action != "" {
		t.Fatal("model timeout")
	}
	b.ziggy.run = ziggyRunner(t.TempDir() + "/missing")
	if ask("¿Hay patio?").Action != "" {
		t.Fatal("missing executable")
	}
}
