package tablecheck

import (
	"fmt"
	"regexp"
)

var checkReference = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func ValidCheckReference(value string) bool {
	return checkReference.MatchString(value)
}

func TableLink(entity, outlet, table int64) string {
	return fmt.Sprintf("/pos#entity=%d&outlet=%d&table=%d", entity, outlet, table)
}
