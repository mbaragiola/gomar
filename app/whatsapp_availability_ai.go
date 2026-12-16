package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// The optional model can only suggest search parameters. Never pass through
// its text, a customer identifier, the conversation or any booking tools.
func (b *whatsappBot) parseAvailability(ctx context.Context, query string, ai aiTurn) (string, int, bool) {
	now := ai.now
	if b.openAIKey == "" || len(query) > 180 || strings.ContainsAny(query, "@+|") || strings.Contains(strings.ToLower(query), "confirmo") {
		return "", 0, false
	}
	prompt := "Today in Argentina is " + now.In(reservationLocation).Format(time.DateOnly) + ". Extract only a clear reservation date and party size. Return JSON with date (YYYY-MM-DD) and people (integer). Return {} if either is unclear."
	var result struct {
		Date   string
		People int
	}
	if !b.classify(ctx, ai, prompt, query, &result) || result.People < 1 || result.People > 12 {
		return "", 0, false
	}
	date, err := reservationDay(result.Date)
	if err != nil || !reservationBookableDay(date, now) {
		return "", 0, false
	}
	return result.Date, result.People, true
}

func (b *whatsappBot) classify(ctx context.Context, ai aiTurn, prompt, query string, result any) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"model": "gpt-4.1-mini", "store": false, "max_completion_tokens": 64,
		"response_format": map[string]string{"type": "json_object"},
		"messages":        []map[string]string{{"role": "system", "content": prompt}, {"role": "user", "content": query}},
	})
	if err != nil || len(body) > 2048 || !b.reserveCall(ctx, ai) {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+b.openAIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var out struct {
		Usage struct {
			Input  int64 `json:"prompt_tokens"`
			Output int64 `json:"completion_tokens"`
		}
		Choices []struct{ Message struct{ Content string } }
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&out) != nil || !b.reconcile(ctx, ai, out.Usage.Input, out.Usage.Output) || len(out.Choices) != 1 {
		return false
	}
	return json.Unmarshal([]byte(out.Choices[0].Message.Content), result) == nil
}
