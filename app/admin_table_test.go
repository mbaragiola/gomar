package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminCatalogHeaders(t *testing.T) {
	for _, second := range []string{"", "CUIT"} {
		w := httptest.NewRecorder()
		renderAdmin(w, adminPage{
			Title: "Catálogo", FirstHeader: "Nombre", SecondHeader: second,
			Rows: []adminCatalogRow{{First: "Café", Second: "123"}},
		})
		body := w.Body.String()
		if !strings.Contains(body, `<th scope="col">Nombre</th>`) || !strings.Contains(body, `<th scope="row">Café</th>`) {
			t.Fatal("catalog needs column and row headers")
		}
		if strings.Contains(body, `<th scope="col">CUIT</th>`) != (second != "") ||
			strings.Contains(body, "<td>123</td>") != (second != "") {
			t.Fatal("second column and header must appear together")
		}
	}
}
