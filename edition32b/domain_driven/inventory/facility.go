// Package inventory owns physical custody and stock commitments.
package inventory

import "network/decision"

type Stock struct {
	Saleable, Reserved, Quarantine, Scrapped int
}

func (s Stock) Free() int { return s.Saleable - s.Reserved }

type Facility struct {
	Capacity int
	Status   string
	Stock    map[string]Stock
}

func (f *Facility) Space() int {
	remaining := f.Capacity
	for _, s := range f.Stock {
		remaining -= s.Saleable + s.Quarantine
	}
	return remaining
}

func (f *Facility) Restrict(status string) decision.Code {
	if f == nil {
		return decision.Missing
	}
	if status != "open" && status != "frozen" {
		return decision.Invalid
	}
	f.Status = status
	return decision.OK
}

func (f *Facility) available() decision.Code {
	if f == nil {
		return decision.Missing
	}
	if f.Status != "open" {
		return "frozen"
	}
	return decision.OK
}

func (f *Facility) admit(sku string, units int, quarantine bool) decision.Code {
	if units <= 0 {
		return decision.Invalid
	}
	if d := f.available(); d != decision.OK {
		return d
	}
	if units > f.Space() {
		return "capacity"
	}
	s := f.Stock[sku]
	if quarantine {
		s.Quarantine += units
	} else {
		s.Saleable += units
	}
	f.Stock[sku] = s
	return decision.OK
}

func (f *Facility) dispose(sku string, units int, disposition string) {
	s := f.Stock[sku]
	s.Quarantine -= units
	if disposition == "release" {
		s.Saleable += units
	} else {
		s.Scrapped += units
	}
	f.Stock[sku] = s
}

func (f *Facility) hold(sku string, units int) decision.Code {
	if units <= 0 {
		return decision.Invalid
	}
	if d := f.available(); d != decision.OK {
		return d
	}
	s := f.Stock[sku]
	if units > s.Free() {
		return "shortage"
	}
	s.Reserved += units
	f.Stock[sku] = s
	return decision.OK
}

func (f *Facility) consumeHold(sku string, units int, dispatch bool) decision.Code {
	s := f.Stock[sku]
	if dispatch {
		if d := f.available(); d != decision.OK {
			return d
		}
		s.Saleable -= units
	}
	s.Reserved -= units
	f.Stock[sku] = s
	return decision.OK
}
