package counting

import "network/decision"

type Bin struct {
	Code, Status                string
	First, Second, Final        int
	Recorder, Checker, Resolver string
}

func (p Program) Lookup(id string) (*Sheet, *Bin) {
	s := p.Sheets[p.BinSheet[id]]
	if s == nil {
		return nil, nil
	}
	return s, s.Bins[id]
}

func (p Program) Zone(id, sheet, code string) decision.Code {
	if _, ok := p.BinSheet[id]; ok {
		return decision.Duplicate
	}
	s := p.Sheets[sheet]
	if s == nil {
		return decision.Missing
	}
	if s.Status != "counting" {
		return decision.Conflict
	}
	for _, b := range s.Bins {
		if b.Status != "empty" {
			return decision.Conflict
		}
	}
	for _, b := range s.Bins {
		if b.Code == code {
			return decision.Duplicate
		}
	}
	if len(s.Bins) >= 100 {
		return "limit"
	}
	s.Bins[id] = &Bin{Code: code, Status: "empty"}
	p.BinSheet[id] = sheet
	return decision.OK
}

func (b *Bin) participated(actor string) bool {
	return actor == b.Recorder || actor == b.Checker || actor == b.Resolver
}

// Each transition consumes one independent reading. A contested bin
// cannot contribute either preliminary number to the sheet total.
func (p Program) ReadBin(id, required, actor string, units int) decision.Code {
	s, b := p.Lookup(id)
	if b == nil {
		return decision.Missing
	}
	if s.Status != "counting" || b.Status != required {
		return decision.Conflict
	}
	if s.Planner == actor || b.participated(actor) {
		return decision.Forbidden
	}
	if units < 0 || units > 1000000 {
		return decision.Invalid
	}
	switch required {
	case "empty":
		b.First, b.Recorder, b.Status = units, actor, "blind"
	case "blind":
		b.Second, b.Checker, b.Status = units, actor, "contested"
		if units == b.First {
			b.Final, b.Status = units, "agreed"
		}
	case "contested":
		b.Final, b.Resolver, b.Status = units, actor, "resolved"
	default:
		return decision.Conflict
	}
	return decision.OK
}

type Exposure struct{ Bins, Unfinished, Contested, Resolved, Units int }

func (s *Sheet) Exposure() Exposure {
	e := Exposure{Bins: len(s.Bins)}
	for _, b := range s.Bins {
		switch b.Status {
		case "contested":
			e.Contested++
			e.Unfinished++
		case "blind", "empty":
			e.Unfinished++
		case "resolved":
			e.Resolved++
			e.Units += b.Final
		case "agreed":
			e.Units += b.Final
		}
	}
	return e
}
