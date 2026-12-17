package gomarmcp

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mbaragiola/gomar/app/internal/mcpclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestPackagedPOSTableCheckHandoff(t *testing.T) {
	const native = "/pos#entity=1&outlet=2&table=7"
	const ref = "00112233-4455-4677-8899-aabbccddeeff"
	const allowedKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	const readerKey = "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBA"
	const items = "Pan reservado"
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RawQuery != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		switch {
		case r.Header.Get("Authorization") != "Bearer "+allowedKey:
			http.Error(w, "forbidden", http.StatusForbidden)
		case r.URL.Path != "/api/v1/mcp/entities/1/outlets/2/pos-table-checks/7":
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"table_number": 7, "total_minor": 750, "state": "untendered", "fiscal_status": "needs_reconciliation",
				"handoff_url": native, "check_ref": ref, "items": []string{items},
			})
		}
	})
	for _, tt := range []struct {
		name, key      string
		entity, outlet int
		denied         bool
	}{
		{"allowed", allowedKey, 1, 2, false},
		{"no selling permission", readerKey, 1, 2, true},
		{"other outlet", allowedKey, 1, 3, true},
		{"other entity", allowedKey, 2, 2, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			backend, err := mcpclient.NewLocal("http://127.0.0.1", tt.key, handler)
			if err != nil {
				t.Fatal(err)
			}
			clientWire, serverWire := mcp.NewInMemoryTransports()
			ss, err := NewReadServer(backend).Connect(t.Context(), serverWire, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ss.Close()
			client := mcp.NewClient(&mcp.Implementation{Name: "table-qa", Version: "1"}, nil)
			session, err := client.Connect(t.Context(), clientWire, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "gomar_read_pos_table_check",
				Arguments: map[string]int{"entity_id": tt.entity, "outlet_id": tt.outlet, "table_number": 7},
			})
			if err != nil || result.IsError != tt.denied {
				t.Fatalf("unexpected tool result: %+v, %v", result, err)
			}
			wire, err := json.Marshal(result)
			if err != nil || strings.Contains(string(wire), items) {
				t.Fatalf("unexpected tool payload: %s, %v", wire, err)
			}
			if tt.denied {
				if result.StructuredContent != nil || strings.Contains(string(wire), ref) || strings.Contains(string(wire), "needs_reconciliation") {
					t.Fatalf("denied call returned check data: %s", wire)
				}
				return
			}
			got, ok := result.StructuredContent.(map[string]any)
			if !ok || len(got) != 5 || got["fiscal_status"] != "needs_reconciliation" || got["table_number"] != float64(7) || got["total_minor"] != float64(750) ||
				got["state"] != "untendered" || got["handoff_url"] != native+"&check="+ref {
				t.Fatalf("unexpected check data: %+v", got)
			}
		})
	}
}
