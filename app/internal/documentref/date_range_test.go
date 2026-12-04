package documentref

import "testing"

func TestTotalsDateRange(t *testing.T) {
	for _, tc := range []struct {
		dates DateRange
		valid bool
	}{
		{DateRange{"2026-11-01", "2026-11-30"}, true},
		{DateRange{"2024-01-01", "2024-12-31"}, true},
		{DateRange{"2024-01-01", "2025-01-01"}, false},
		{DateRange{"2024-02-29", "2024-02-29"}, true},
		{DateRange{"2026-02-29", "2026-03-01"}, false},
		{DateRange{"2026-11-30", "2026-11-01"}, false},
		{DateRange{"", "2026-11-30"}, false},
		{DateRange{"0000-01-01", "0000-01-01"}, false},
	} {
		if tc.dates.Valid() != tc.valid {
			t.Errorf("range %+v: want valid=%v", tc.dates, tc.valid)
		}
	}
}
