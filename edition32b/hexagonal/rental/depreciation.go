package rental

import "network/application"

type Valuation struct {
	Cost, Accumulated, Book, Disposal, Gain int
}

func (c *Class) value(a *Asset, day int) Valuation {
	disposed := a.DisposalDay != 0 && day >= a.DisposalDay
	if disposed {
		day = a.DisposalDay
	}
	elapsed := min(day-a.Commission, c.Life)
	accumulated := (c.Cost - c.Salvage) * elapsed / c.Life
	v := Valuation{Cost: c.Cost, Accumulated: accumulated, Book: c.Cost - accumulated}
	if disposed {
		v.Disposal, v.Gain = a.Proceeds, a.Proceeds-v.Book
	}
	return v
}

func (r *Register) Value(id string, day int) (Valuation, application.Status) {
	a := r.Assets[id]
	if a == nil {
		return Valuation{}, application.Missing
	}
	if a.Commission == 0 {
		return Valuation{}, application.Conflict
	}
	if day < a.Commission || day > r.Today {
		return Valuation{}, application.Invalid
	}
	return r.Classes[a.Class].value(a, day), application.OK
}

type Snapshot struct {
	Site                                         string
	Day, InService, Cost, Accumulated, TotalGain int
}

func (s Snapshot) Book() int { return s.Cost - s.Accumulated }

func (r *Register) Snapshot(id, site string) application.Status {
	if _, exists := r.Capital[id]; exists {
		return application.Duplicate
	}
	s := Snapshot{Site: site, Day: r.Today}
	for _, a := range r.Assets {
		if a.Site != site || a.Commission == 0 {
			continue
		}
		v := r.Classes[a.Class].value(a, r.Today)
		if a.DisposalDay != 0 {
			s.TotalGain += v.Gain
			continue
		}
		s.InService++
		s.Cost += v.Cost
		s.Accumulated += v.Accumulated
	}
	r.Capital[id] = s
	return application.OK
}
