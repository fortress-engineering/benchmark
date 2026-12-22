package count

import "network/application"

type Bin struct {
	Sheet, Code, Status         string
	First, Second, Final        int
	Recorder, Checker, Resolver string
}

func (o *Office) Zone(id, sheet, code string) application.Status {
	if o.Bins[id] != nil {
		return application.Duplicate
	}
	s := o.Sheets[sheet]
	if s == nil {
		return application.Missing
	}
	if s.Status != "counting" {
		return application.Conflict
	}
	for _, key := range s.Bins {
		if o.Bins[key].Status != "empty" {
			return application.Conflict
		}
	}
	for _, key := range s.Bins {
		if o.Bins[key].Code == code {
			return application.Duplicate
		}
	}
	if len(s.Bins) >= 100 {
		return "limit"
	}
	o.Bins[id] = &Bin{Sheet: sheet, Code: code, Status: "empty"}
	s.Bins = append(s.Bins, id)
	return application.OK
}

func (b *Bin) involved(actor string) bool {
	return actor == b.Recorder || actor == b.Checker || actor == b.Resolver
}

func (o *Office) reading(id, actor string, units int, expected string) (*Bin, application.Status) {
	b := o.Bins[id]
	if b == nil {
		return nil, application.Missing
	}
	s := o.Sheets[b.Sheet]
	if b.Status != expected || s.Status != "counting" {
		return nil, application.Conflict
	}
	if s.Planner == actor || b.involved(actor) {
		return nil, application.Forbidden
	}
	if units < 0 || units > 1000000 {
		return nil, application.Invalid
	}
	return b, application.OK
}

func (o *Office) Observe(id, actor string, units int) application.Status {
	b, status := o.reading(id, actor, units, "empty")
	if status != application.OK {
		return status
	}
	b.First, b.Recorder, b.Status = units, actor, "blind"
	return application.OK
}

func (o *Office) Check(id, actor string, units int) application.Status {
	b, status := o.reading(id, actor, units, "blind")
	if status != application.OK {
		return status
	}
	b.Second, b.Checker = units, actor
	if units == b.First {
		b.Final, b.Status = units, "agreed"
	} else {
		b.Status = "contested"
	}
	return application.OK
}

func (o *Office) Resolve(id, actor string, units int) application.Status {
	b, status := o.reading(id, actor, units, "contested")
	if status != application.OK {
		return status
	}
	b.Final, b.Resolver, b.Status = units, actor, "resolved"
	return application.OK
}

type Exposure struct{ Bins, Unfinished, Contested, Resolved, Units int }

func (o *Office) Exposure(s *Sheet) Exposure {
	e := Exposure{Bins: len(s.Bins)}
	for _, key := range s.Bins {
		b := o.Bins[key]
		switch b.Status {
		case "resolved":
			e.Resolved++
			e.Units += b.Final
		case "agreed":
			e.Units += b.Final
		case "contested":
			e.Contested++
			e.Unfinished++
		default:
			e.Unfinished++
		}
	}
	return e
}
