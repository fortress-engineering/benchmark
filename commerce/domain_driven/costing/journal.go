package costing

import "network/decision"

type Amounts struct {
	Inventory, Loss, Materials, Labor int
}

type Entry struct {
	Job, Actor string
	Day        int
	Amounts
}

type Statement struct {
	Site          string
	Day, Unposted int
	Amounts
}

type Journal struct {
	Entries    map[string]Entry
	Posted     map[string]string
	Statements map[string]Statement
}

func New() Journal {
	return Journal{Entries: map[string]Entry{}, Posted: map[string]string{}, Statements: map[string]Statement{}}
}

func (l Journal) Post(id, ref, actor string, today int, b *Batch) decision.Code {
	if _, exists := l.Entries[id]; exists {
		return decision.Duplicate
	}
	if b == nil {
		return decision.Missing
	}
	if !b.Waste && !b.Stocked {
		return decision.Conflict
	}
	if _, exists := l.Posted[ref]; exists {
		return decision.Duplicate
	}
	if actor == b.Planner || actor == b.Team || actor == b.Signer {
		return decision.Forbidden
	}
	e := Entry{Job: ref, Actor: actor, Day: today}
	e.Materials, e.Labor = b.Materials, b.Minutes*b.Rate
	if b.Waste {
		e.Loss = b.Actual()
	} else {
		e.Inventory = b.Actual()
	}
	l.Entries[id], l.Posted[ref] = e, id
	return decision.OK
}

func (l Journal) Seal(id, site string, today int, finished map[string]*Batch) decision.Code {
	if _, exists := l.Statements[id]; exists {
		return decision.Duplicate
	}
	s := Statement{Site: site, Day: today}
	for job, b := range finished {
		entry, posted := l.Posted[job]
		if !posted {
			s.Unposted += b.Actual()
			continue
		}
		e := l.Entries[entry]
		s.Inventory += e.Inventory
		s.Loss += e.Loss
		s.Materials += e.Materials
		s.Labor += e.Labor
	}
	l.Statements[id] = s
	return decision.OK
}
