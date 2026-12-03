package main

import (
	"crypto/rand"
	"encoding/hex"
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
