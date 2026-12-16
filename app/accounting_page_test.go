package main

import (
	"net/url"
	"testing"
)

func TestAccountingPage(t *testing.T) {
	for _, invalid := range []string{"limit=0", "limit=51", "limit=1&limit=2", "offset=-1", "offset=1.5", "offset=2147483648"} {
		query, _ := url.ParseQuery(invalid)
		if _, _, err := accountingPage(query); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
	if limit, offset, err := accountingPage(nil); err != nil || limit != 50 || offset != 0 {
		t.Fatal(limit, offset, err)
	}
}
