package main

import "network/wire"

type countReport struct {
	Site                                                                   string
	Day, Applied, Obsolete, Abandoned, Within, Net, Absolute, Largest, Due int
}

func (b *countBook) history(c wire.Command) wire.Result {
	switch c.Op {
	case "classify":
		l := b.Lines[c.ID]
		if l == nil {
			return result("missing")
		}
		applied, exact, short, over := 0, 0, 0, 0
		for _, s := range b.Sheets {
			if s.Line != c.ID || s.Status != "applied" {
				continue
			}
			applied++
			if s.Delta == 0 {
				exact++
			}
			short += max(-s.Delta, 0)
			over += max(s.Delta, 0)
		}
		return row(c.ID, l.Site, b.Policies[l.Policy].SKU, l.Due, l.Open, applied, exact, short, over)
	case "report":
		r, ok := b.Reports[c.ID]
		if !ok {
			return result("missing")
		}
		if c.Version == 1 {
			return row(c.ID, r.Site, r.Day, r.Applied, r.Obsolete, r.Abandoned, r.Within)
		}
		return row(c.ID, r.Site, r.Day, r.Applied, r.Obsolete, r.Abandoned, r.Within, r.Net, r.Absolute, r.Largest, r.Due)
	}
	if _, ok := b.Reports[c.ID]; ok {
		return result("duplicate")
	}
	r := countReport{Site: c.Site, Day: b.Day, Due: len(b.due(c.Site))}
	for _, s := range b.Sheets {
		if b.Lines[s.Line].Site != c.Site {
			continue
		}
		switch s.Status {
		case "applied":
			r.Applied++
			if s.Within {
				r.Within++
			}
			r.Net += s.Value
			r.Absolute += max(s.Value, -s.Value)
			r.Largest = max(r.Largest, -s.Value)
		case "obsolete":
			r.Obsolete++
		case "abandoned":
			r.Abandoned++
		}
	}
	b.Reports[c.ID] = r
	return result("ok")
}
