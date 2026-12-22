package equipment

import "network/decision"

type Valuation struct{ Cost, Accumulated, Book, Disposal, Gain int }

func (r Register) Value(id string, day, today int) (Valuation, decision.Code) {
	a := r.Assets[id]
	if a == nil {
		return Valuation{}, decision.Missing
	}
	if a.Commission == 0 {
		return Valuation{}, decision.Conflict
	}
	if day < a.Commission || day > today {
		return Valuation{}, decision.Invalid
	}
	return a.value(r.Classes[a.Class], day), decision.OK
}

// A historical valuation must not reveal a subsequent disposal.
func (a *Asset) value(c *Class, day int) Valuation {
	v := Valuation{Cost: c.Cost}
	disposed := a.DisposalDay != 0 && a.DisposalDay <= day
	if disposed {
		day = a.DisposalDay
	}
	elapsed := min(day-a.Commission, c.Life)
	v.Accumulated = (c.Cost - c.Salvage) * elapsed / c.Life
	v.Book = c.Cost - v.Accumulated
	if disposed {
		v.Disposal = a.Proceeds
		v.Gain = a.Proceeds - v.Book
	}
	return v
}

type Capital struct {
	Site                                         string
	Day, InService, Cost, Accumulated, TotalGain int
}

func (r Register) Snapshot(id, site string, day int) decision.Code {
	if _, exists := r.Statements[id]; exists {
		return decision.Duplicate
	}
	s := Capital{Site: site, Day: day}
	for _, a := range r.Assets {
		if a.Site != site || a.Commission == 0 {
			continue
		}
		v := a.value(r.Classes[a.Class], day)
		if a.DisposalDay != 0 {
			s.TotalGain += v.Gain
			continue
		}
		s.InService++
		s.Cost += v.Cost
		s.Accumulated += v.Accumulated
	}
	r.Statements[id] = s
	return decision.OK
}
