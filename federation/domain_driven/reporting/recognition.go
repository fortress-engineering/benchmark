package reporting

import "network/wire"

// The ledger owns the business calendar and indexes that impose uniqueness
// across agreements and periods. A commitment belongs to one agreement.
type revenueLedger struct {
	Schema, Today, Closed int
	OpenCut               string
	Books                 map[string]*revenueBook
	Agreements            map[string]*agreement
	LineOwners            map[string]string
	Cuts                  map[string]*reportingCut
	EntryCuts             map[string]string
	Proposals             map[string]*creditProposal
}

func newRevenueLedger() *revenueLedger {
	return &revenueLedger{
		Schema: 1, Today: 1,
		Books: map[string]*revenueBook{}, Agreements: map[string]*agreement{}, LineOwners: map[string]string{},
		Cuts: map[string]*reportingCut{}, EntryCuts: map[string]string{}, Proposals: map[string]*creditProposal{},
	}
}

func (l *revenueLedger) validateLayout() {
	if l.Schema != 1 && l.Schema != 2 {
		panic("invalid recognition schema")
	}
	for _, a := range l.Agreements {
		if l.Schema == 1 {
			if a.Price < 1 || a.Original != 0 || a.Consideration != nil {
				panic("invalid original price")
			}
		} else if a.Price != 0 || a.Original < 1 || a.Consideration == nil || a.Consideration.Current < 1 || a.Consideration.Revision < 1 {
			panic("invalid revised price")
		}
	}
}

func (l *revenueLedger) acquire(id, book, kind, key, maker string, s revenueSources) string {
	if l.Agreements[id] != nil {
		return "duplicate"
	}
	b := l.Books[book]
	if b == nil {
		return "missing"
	}
	if b.Status != "open" {
		return "conflict"
	}
	if kind != "trade" && kind != "term" && kind != "transfer" {
		return "invalid"
	}
	for _, a := range l.Agreements {
		if a.Status != "void" && a.Kind == kind && a.Key == key {
			return "duplicate"
		}
	}
	if maker == b.Controller {
		return "separation"
	}
	amount, err := s.valuation(kind, key)
	if err != "" {
		return err
	}
	if amount < 1 || amount > 1000000 {
		return "invalid"
	}
	a := &agreement{Book: book, Kind: kind, Key: key, Maker: maker, Price: amount, Status: "draft", Lines: map[string]*commitment{}}
	if l.Schema == 2 {
		a.upgrade()
	}
	l.Agreements[id] = a
	return ""
}

func (l *revenueLedger) handle(c wire.Command, s revenueSources) wire.Result {
	id := c.ID
	switch c.Op {
	case "book":
		if l.Books[id] != nil {
			return decision("duplicate")
		}
		company, err := s.activeCompany(c.Ref)
		if err != "" {
			return decision(err)
		}
		l.Books[id] = &revenueBook{Unit: c.Ref, Company: company, Controller: c.Actor, Status: "open"}
		return decision("")
	case "lock", "unlock", "owner":
		b := l.Books[id]
		if b == nil {
			return decision("missing")
		}
		if c.Op == "lock" {
			return decision(b.changeAccess("open", "locked"))
		}
		if c.Op == "unlock" {
			return decision(b.changeAccess("locked", "open"))
		}
		return row(id, b.Unit, b.Company, b.Controller, b.Status)
	case "advance":
		if c.Day <= l.Today {
			return decision("stale")
		}
		if c.Day > 365000 {
			return decision("invalid")
		}
		l.Today = c.Day
		return decision("")
	case "calendar":
		return row("schema", l.Schema, l.Today, l.Closed, l.OpenCut)
	case "migrate":
		if l.Schema != 1 {
			return decision("conflict")
		}
		for _, a := range l.Agreements {
			a.upgrade()
		}
		l.Schema = 2
		return decision("")
	case "acquire":
		return decision(l.acquire(id, c.Ref, c.Kind, c.Key, c.Actor, s))
	case "origin", "position", "cancel", "submit", "authorize", "return":
		a := l.Agreements[id]
		if a == nil {
			return decision("missing")
		}
		switch c.Op {
		case "origin":
			return row(id, a.Book, a.Kind, a.Key, a.Maker, a.original(), a.Status)
		case "position":
			sealed := a.sealedRevenue()
			return row(id, a.current(), sealed, a.current()-sealed)
		case "cancel":
			return decision(a.cancel(c.Actor))
		case "submit":
			return decision(a.submit())
		case "authorize":
			b := l.Books[a.Book]
			return decision(a.authorize(l.OpenCut != "", c.Actor, b.Controller, l.Closed, func() string {
				return s.authorize(id, c.Key, b.Unit, c.Actor, a.original())
			}))
		case "return":
			return decision(a.returnToDraft(func() string { return s.requireUnsigned(id) }))
		}
	case "split":
		if _, exists := l.LineOwners[id]; exists {
			return decision("duplicate")
		}
		a := l.Agreements[c.Ref]
		if a == nil {
			return decision("missing")
		}
		if err := a.split(id, int64(c.Amount), c.Day, c.Units, c.Kind, l.Closed); err != "" {
			return decision(err)
		}
		l.LineOwners[id] = c.Ref
		return decision("")
	case "remove", "deliver", "line":
		owner, exists := l.LineOwners[id]
		if !exists {
			return decision("missing")
		}
		a := l.Agreements[owner]
		line := a.Lines[id]
		if c.Op == "remove" {
			return decision(a.remove(id))
		}
		if c.Op == "deliver" {
			return decision(line.deliver(c.Day, l.Today, l.Closed, l.OpenCut != ""))
		}
		parts := []any{owner, line.Price, line.Start, line.End, line.Kind, line.Status, line.Allocation}
		if c.Version != 1 {
			parts = append(parts, line.Delivery)
		}
		return row(id, parts...)
	case "cut":
		return decision(l.openCut(id, c.Day))
	case "calculate":
		return decision(l.calculate(id, c.Ref, c.Key))
	case "seal", "abandon":
		return decision(l.closeCut(id, c.Op == "seal"))
	case "period":
		cut := l.Cuts[id]
		if cut == nil {
			return decision("missing")
		}
		return row(id, cut.Day, cut.Status, cut.Count, len(cut.Entries))
	case "movement":
		cut, exists := l.EntryCuts[id]
		if !exists {
			return decision("missing")
		}
		m := l.Cuts[cut].Entries[id]
		return row(id, cut, m.Line, m.Delta, m.Target, m.Status)
	case "propose", "reject", "apply", "offer", "revision", "roll":
		if l.Schema != 2 {
			return decision("upgrade")
		}
		return l.revisions(c)
	}
	return decision("unknown")
}

func (l *revenueLedger) revisions(c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "roll":
		cut := l.Cuts[id]
		if cut == nil {
			return decision("missing")
		}
		if cut.Status != "sealed" {
			return decision("conflict")
		}
		rows := map[string]string{}
		for key, entry := range cut.Entries {
			owner := l.LineOwners[entry.Line]
			rows[key] = fields(l.Agreements[owner].Book, owner, entry.Line, entry.Delta)
		}
		return projection(rows)
	case "revision":
		a := l.Agreements[id]
		if a == nil {
			return decision("missing")
		}
		return row(id, a.Consideration.Revision, a.current(), a.Original)
	case "propose":
		if l.Proposals[id] != nil {
			return decision("duplicate")
		}
		a := l.Agreements[c.Ref]
		if a == nil {
			return decision("missing")
		}
		proposal, err := a.propose(c.Ref, c.Actor, l.Books[a.Book].Controller, int64(c.Amount))
		if err != "" {
			return decision(err)
		}
		l.Proposals[id] = proposal
		return decision("")
	case "reject", "apply", "offer":
		p := l.Proposals[id]
		if p == nil {
			return decision("missing")
		}
		a := l.Agreements[p.Agreement]
		controller := l.Books[a.Book].Controller
		if c.Op == "reject" {
			return decision(p.reject(c.Actor, controller))
		}
		if c.Op == "apply" {
			return decision(a.apply(p, l.OpenCut != "", c.Actor, controller))
		}
		return row(id, p.Agreement, p.Actor, p.Amount, p.Revision, p.Status)
	}
	return decision("unknown")
}
