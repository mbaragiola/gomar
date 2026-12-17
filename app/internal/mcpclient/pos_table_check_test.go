package mcpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestPOSTableCheckRequiresExactSameOriginHandoff(t *testing.T) {
	const native = "/pos#entity=1&outlet=2&table=7"
	const api = "/api/v1/mcp/entities/1/outlets/2/pos-table-checks/7"
	const check = "00112233-4455-4677-8899-aabbccddeeff"
	for _, tt := range []struct {
		name, link, state, ref string
		wantOK                 bool
	}{
		{"exact", native, "untendered", check, true},
		{"manual records", native, "manual_records", check, true},
		{"ready for review", native, "ready_for_review", check, true},
		{"different entity", "/pos#entity=2&outlet=2&table=7", "untendered", check, false},
		{"different outlet", "/pos#entity=1&outlet=3&table=7", "untendered", check, false},
		{"different table", "/pos#entity=1&outlet=2&table=8", "untendered", check, false},
		{"absolute address", "https://example.com" + native, "untendered", check, false},
		{"extra fragment field", native + "&check=" + check, "untendered", check, false},
		{"unexpected status", native, "recorded", check, false},
		{"missing reference", native, "untendered", "", false},
		{"numeric ID", native, "untendered", "42", false},
		{"uppercase reference", native, "untendered", "00112233-4455-4677-8899-AABBCCDDEEFF", false},
		{"reference suffix", native, "untendered", check + "&table=8", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewLocal("http://127.0.0.1", fakeToken, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != api || r.URL.RawQuery != "" {
					t.Error("unexpected request")
				}
				w.Header().Set("Content-Type", "application/json")
				body := map[string]any{
					"table_number": 7, "total_minor": 1234, "handoff_url": tt.link, "state": tt.state,
					"fiscal_status": "pending", "items": []string{"must-not-escape"},
				}
				if tt.ref != "" {
					body["check_ref"] = tt.ref
				}
				_ = json.NewEncoder(w).Encode(body)
			}))
			if err != nil {
				t.Fatal(err)
			}
			got, err := client.ReadPOSTableCheck(context.Background(), 1, 2, 7)
			if !tt.wantOK {
				if err != invalidResponse || got != (POSTableCheck{}) {
					t.Fatalf("expected no result for a wrong envelope: %+v %v", got, err)
				}
				return
			}
			if err != nil || got != (POSTableCheck{7, 1234, tt.state, native + "&check=" + check, "pending"}) {
				t.Fatalf("wrong result: %+v %v", got, err)
			}
		})
	}
}
