package inventory

import "network/decision"

type Adjustment struct {
	Site, SKU               string
	Before, Reserved, After int
	Supervisor              string
}

// Compare the observed values, not a generation number. Replay must
// precede the comparison because other inventory operations can intervene.
func (w Custody) Adjust(id string, a Adjustment) decision.Code {
	if prior, ok := w.Adjustments[id]; ok {
		if prior != a {
			return decision.Conflict
		}
		return decision.OK
	}
	if min(a.Before, a.Reserved, a.After) < 0 || max(a.Before, a.Reserved, a.After) > 1000000 {
		return decision.Invalid
	}
	f := w.Sites[a.Site]
	if d := f.available(); d != decision.OK {
		return d
	}
	s := f.Stock[a.SKU]
	if s.Saleable != a.Before || s.Reserved != a.Reserved {
		return "stale"
	}
	if a.After < s.Reserved {
		return "shortage"
	}
	if a.After-a.Before > f.Space() {
		return "capacity"
	}
	s.Saleable = a.After
	f.Stock[a.SKU] = s
	w.Adjustments[id] = a
	return decision.OK
}
