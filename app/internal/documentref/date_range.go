package documentref

import "time"

// DateRange bounds purchase totals by inclusive dates printed on documents.
type DateRange struct {
	From string `json:"from" jsonschema:"Primera fecha de emisión incluida, AAAA-MM-DD"`
	To   string `json:"to" jsonschema:"Última fecha de emisión incluida, AAAA-MM-DD"`
}

func (r DateRange) Valid() bool {
	from, first := time.Parse(time.DateOnly, r.From)
	to, last := time.Parse(time.DateOnly, r.To)
	return first == nil && last == nil && from.Year() >= 1 && to.Year() >= 1 &&
		from.Format(time.DateOnly) == r.From && to.Format(time.DateOnly) == r.To &&
		!to.Before(from) && !to.After(from.AddDate(0, 0, 365))
}
