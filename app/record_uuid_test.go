package main

import (
	"strings"
	"testing"
	"time"
)

func TestNewRecordUUIDv7(t *testing.T) {
	const milliseconds = 0x0123456789ab
	now := time.UnixMilli(milliseconds)
	first := newRecordUUIDv7(now)
	if canonicalRecordUUID(first) != first || !strings.HasPrefix(first, "01234567-89ab-7") || !strings.ContainsRune("89ab", rune(first[19])) {
		t.Fatalf("invalid UUIDv7: %s", first)
	}
	if next := newRecordUUIDv7(now.Add(time.Millisecond)); next <= first {
		t.Fatalf("later UUIDv7 %s sorted before %s", next, first)
	}
}
