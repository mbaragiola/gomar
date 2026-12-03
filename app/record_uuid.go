package main

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

func newRecordUUIDv7(now time.Time) string {
	var raw [16]byte
	rand.Read(raw[:])
	milliseconds := uint64(now.UnixMilli())
	for i := 5; i >= 0; i-- {
		raw[i] = byte(milliseconds)
		milliseconds >>= 8
	}
	raw[6] = (raw[6] & 0x0f) | 0x70
	raw[8] = (raw[8] & 0x3f) | 0x80
	value := hex.EncodeToString(raw[:])
	return value[:8] + "-" + value[8:12] + "-" + value[12:16] + "-" + value[16:20] + "-" + value[20:]
}

func canonicalRecordUUID(input string) string {
	if len(input) != 36 {
		return ""
	}
	id := strings.ToLower(input)
	if len(id) != len(input) {
		return ""
	}
	for i := range len(id) {
		b := id[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if b != '-' {
				return ""
			}
		} else if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f') {
			return ""
		}
	}
	return id
}
