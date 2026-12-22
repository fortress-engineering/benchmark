package reporting

import (
	"strconv"

	"network/wire"
)

type groupOffice struct {
	Groups  map[string]*group
	Members map[string]*member
	Packs   map[string]*pack
}

func newGroupOffice() *groupOffice {
	return &groupOffice{Groups: map[string]*group{}, Members: map[string]*member{}, Packs: map[string]*pack{}}
}

func (o *groupOffice) admit(id, groupID, book string, share int64, s groupSources) string {
	if o.Members[id] != nil {
		return "duplicate"
	}
	if o.Groups[groupID] == nil {
		return "missing"
	}
	for _, m := range o.Members {
		if m.Group == groupID && m.Identity.Book == book {
			return "duplicate"
		}
	}
	m := &member{Group: groupID, Status: "active"}
	if err := m.stake(share); err != "" {
		return err
	}
	identity, err := s.owner(book)
	if err != "" {
		return err
	}
	m.Identity = identity
	o.Members[id] = m
	return ""
}

func (o *groupOffice) open(id, groupID, cut, actor string) string {
	if o.Packs[id] != nil {
		return "duplicate"
	}
	g := o.Groups[groupID]
	if g == nil {
		return "missing"
	}
	for _, p := range o.Packs {
		if p.Group == groupID && p.Cut == cut && p.Status != "void" {
			return "duplicate"
		}
	}
	if actor == g.Officer {
		return "separation"
	}
	p, err := freezePerimeter(groupID, cut, actor, o.Members)
	if err != "" {
		return err
	}
	o.Packs[id] = p
	return ""
}

func (o *groupOffice) handle(c wire.Command, s groupSources) wire.Result {
	id := c.ID
	switch c.Op {
	case "group":
		if o.Groups[id] != nil {
			return decision("duplicate")
		}
		o.Groups[id] = &group{Officer: c.Actor, Currency: c.Kind}
		return decision("")
	case "member":
		return decision(o.admit(id, c.Ref, c.Key, int64(c.Amount), s))
	case "exclude", "reinstate", "stake", "affiliation":
		m := o.Members[id]
		if m == nil {
			return decision("missing")
		}
		switch c.Op {
		case "exclude":
			return decision(m.changeStatus("active", "excluded"))
		case "reinstate":
			return decision(m.changeStatus("excluded", "active"))
		case "stake":
			return decision(m.stake(int64(c.Amount)))
		}
		return row(id, m.Group, m.Identity.Book, m.Identity.Unit, m.Identity.Company, m.Share, m.Status)
	case "archive":
		g := o.Groups[id]
		if g == nil {
			return decision("missing")
		}
		rows := map[string]string{}
		for i, key := range g.Releases {
			p := o.Packs[key]
			rows[strconv.Itoa(i+1)] = fields(key, p.Cut, p.ReleasedDay)
		}
		return projection(rows)
	case "open":
		return decision(o.open(id, c.Ref, c.Key, c.Actor))
	case "rate", "gather", "classify", "match", "contest", "resolve", "submit", "void", "certify", "release", "perimeter", "imports", "pair", "report", "pack", "variance":
		p := o.Packs[id]
		if p == nil {
			return decision("missing")
		}
		return o.handlePack(p, c, s)
	default:
		return decision("unknown")
	}
}

func (o *groupOffice) handlePack(p *pack, c wire.Command, s groupSources) wire.Result {
	g := o.Groups[p.Group]
	switch c.Op {
	case "rate":
		return decision(p.rate(c.Ref, int64(c.Amount)))
	case "gather":
		return decision(p.gather(s.movements))
	case "classify", "match", "contest", "resolve":
		if p.Status != "gathered" {
			return decision("conflict")
		}
		e := p.Imports[c.Ref]
		if e == nil {
			return decision("missing")
		}
		switch c.Op {
		case "classify":
			return decision(e.classify(s.origin))
		case "match":
			return decision(p.match(e, c.Key, int64(c.Amount), c.Actor, g.Officer))
		case "contest":
			return decision(e.Pair.contest())
		case "resolve":
			return decision(e.Pair.resolve(c.Actor, g.Officer))
		}
	case "submit":
		return decision(p.submit())
	case "void":
		return decision(p.void())
	case "certify":
		return decision(p.certify(c.Actor, g.Officer, func(unit string, count int) string {
			return s.certify(c.ID, c.Ref, unit, c.Actor, count)
		}))
	case "release":
		return decision(g.release(c.ID, p, c.Day))
	case "perimeter":
		rows := map[string]string{}
		for id, m := range p.Perimeter {
			rows[id] = fields(m.Identity.Book, m.Identity.Company, m.Share, m.Rate)
		}
		return projection(rows)
	case "imports":
		rows := map[string]string{}
		for id, e := range p.Imports {
			rows[id] = fields(e.Member, e.Agreement, e.Line, e.Delta, e.Converted, e.Owned)
		}
		return projection(rows)
	case "pair":
		e := p.Imports[c.Ref]
		if e == nil {
			return decision("missing")
		}
		pair := e.Pair
		return row(c.Ref, pair.Status, pair.Source, pair.Counterparty, pair.Signer)
	case "report":
		if p.Status != "submitted" && p.Status != "signed" && p.Status != "released" {
			return decision("conflict")
		}
		rows := map[string]string{}
		for id, v := range p.Totals {
			rows[id] = fields(v.Exposure, v.Attributable, v.Eliminated, v.Reported)
		}
		return projection(rows)
	case "pack":
		parts := []any{p.Group, p.Cut, p.Preparer, p.Status}
		if c.Version != 1 {
			parts = append(parts, p.ReleasedDay, p.Number)
		}
		return row(c.ID, parts...)
	case "variance":
		if p.Status != "released" {
			return decision("conflict")
		}
		changes, err := p.variance(o.Packs[c.Ref])
		if err != "" {
			return decision(err)
		}
		rows := map[string]string{}
		for id, change := range changes {
			rows[id] = strconv.FormatInt(change, 10)
		}
		return projection(rows)
	}
	return decision("unknown")
}
