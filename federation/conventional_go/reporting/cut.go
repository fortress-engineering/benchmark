package reporting

import "network/wire"

type cut struct {
	Day      int
	Status   string
	Included map[string]bool
	Entries  map[string]string // line to movement ID
}

type movement struct {
	Cut, Line, Status string
	Delta, Target     int
}

func (l *ledger) openPeriod(c wire.Command) wire.Result {
	if l.Cuts[c.ID] != nil {
		return result("duplicate")
	}
	if l.OpenCut != "" {
		return result("pending")
	}
	if c.Day <= l.Closed || c.Day > l.Today {
		return result("invalid")
	}
	included := make(map[string]bool)
	for id, a := range l.Agreements {
		if a.Status == "submitted" {
			return result("pending")
		}
		if a.Status == "active" {
			included[id] = true
		}
	}
	l.Cuts[c.ID] = &cut{Day: c.Day, Status: "open", Included: included, Entries: make(map[string]string)}
	l.OpenCut = c.ID
	return result("ok")
}

func (p *line) target(day int) int {
	if p.Kind == "point" {
		if p.Delivery != 0 && p.Delivery <= day {
			return p.Allocation
		}
		return 0
	}
	if day < p.Start {
		return 0
	}
	if day >= p.End {
		return p.Allocation
	}
	return p.Allocation * (day - p.Start + 1) / (p.End - p.Start + 1)
}

func (p *cut) covers(item *line) bool {
	return p.Included[item.Agreement] && (item.Status == "live" || item.Status == "delivered")
}

func (l *ledger) calculate(c wire.Command) wire.Result {
	if l.Movements[c.ID] != nil {
		return result("duplicate")
	}
	p := l.Cuts[c.Ref]
	if p == nil {
		return result("missing")
	}
	if p.Status != "open" {
		return result("conflict")
	}
	item := l.Lines[c.Key]
	if item == nil {
		return result("missing")
	}
	if !p.covers(item) {
		return result("conflict")
	}
	if _, found := p.Entries[c.Key]; found {
		return result("duplicate")
	}

	// A credit changes the cumulative target, never the sealed movements.
	sealed := 0
	for _, e := range l.Movements {
		if e.Line == c.Key && e.Status == "final" {
			sealed += e.Delta
		}
	}
	target := item.target(p.Day)
	l.Movements[c.ID] = &movement{Cut: c.Ref, Line: c.Key, Status: "provisional", Delta: target - sealed, Target: target}
	p.Entries[c.Key] = c.ID
	return result("ok")
}

func (l *ledger) period(c wire.Command) wire.Result {
	switch c.Op {
	case "cut":
		return l.openPeriod(c)
	case "calculate":
		return l.calculate(c)
	case "movement":
		e := l.Movements[c.ID]
		if e == nil {
			return result("missing")
		}
		return row(c.ID, e.Cut, e.Line, e.Delta, e.Target, e.Status)
	}
	p := l.Cuts[c.ID]
	if p == nil {
		return result("missing")
	}
	if c.Op == "period" {
		return row(c.ID, p.Day, p.Status, len(p.Included), len(p.Entries))
	}
	if p.Status != "open" {
		return result("conflict")
	}
	if c.Op == "seal" {
		for id, item := range l.Lines {
			if p.covers(item) && p.Entries[id] == "" {
				return result("incomplete")
			}
		}
		p.Status = "sealed"
		l.Closed = p.Day
		for _, key := range p.Entries {
			l.Movements[key].Status = "final"
		}
	} else {
		p.Status = "abandoned"
		for _, key := range p.Entries {
			l.Movements[key].Status = "discarded"
		}
	}
	l.OpenCut = ""
	return result("ok")
}

func (l *ledger) roll(id string) wire.Result {
	p := l.Cuts[id]
	if p == nil {
		return result("missing")
	}
	if p.Status != "sealed" {
		return result("conflict")
	}
	records := make(map[string]string)
	for lineID, key := range p.Entries {
		agreementID := l.Lines[lineID].Agreement
		records[key] = fields(l.Agreements[agreementID].Book, agreementID, lineID, l.Movements[key].Delta)
	}
	return rows(records)
}
