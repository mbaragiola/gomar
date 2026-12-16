package main

import (
	"strings"
	"testing"
)

func TestOwnerAdmissionInput(t *testing.T) {
	in := ownerAdmission{Operator: "ops", Tenant: "Prueba", Outlet: "Centro", Email: "owner@example.test", Password: "synthetic-owner-394521", CUIT: "00-00000000-0"}
	if !in.valid() || in.CUIT != "00000000000" {
		t.Fatal("valid fixture")
	}
	for _, bad := range []string{"", "owner", "a@example.test,b@example.test", "Name <a@example.test>", "a@example.test\r\nBcc: other@example.test"} {
		in.Email = bad
		if in.valid() {
			t.Fatal("unexpected address", bad)
		}
	}
	in.Email = "owner@example.test"
	in.Tenant = "bad\nname"
	if in.valid() {
		t.Fatal("multiline business")
	}
	in.Tenant = "Prueba"
	in.Password = strings.Repeat("1", 12)
	if in.valid() {
		t.Fatal("weak password")
	}
}
