package main

import "network/wire"

type component struct {
	Ticket, SKU, Status string
	Units, Price        int
}

func (s *serviceState) quotePart(c wire.Command) wire.Result {
	if s.Parts[c.ID] != nil {
		return result("duplicate")
	}
	t := s.Tickets[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "estimated" {
		return result("conflict")
	}
	if c.Units <= 0 || c.Units > 10_000 || c.Amount <= 0 || c.Amount > 100_000 {
		return result("invalid")
	}
	if len(t.Parts) >= 20 {
		return result("limit")
	}
	t.Parts = append(t.Parts, c.ID)
	s.Parts[c.ID] = &component{Ticket: c.Ref, SKU: c.SKU, Units: c.Units, Price: c.Amount, Status: "quoted"}
	return result("ok")
}

func (s *serviceState) component(c wire.Command, call wire.Call) wire.Result {
	p := s.Parts[c.ID]
	if p == nil {
		return result("missing")
	}
	t := s.Tickets[p.Ticket]
	switch c.Op {
	case "component":
		return row(c.ID, p.Ticket, p.SKU, p.Units, p.Price, p.Status)
	case "remove":
		if p.Status != "quoted" || t.Status != "estimated" {
			return result("conflict")
		}
		p.Status = "withdrawn"
	case "reserve":
		if p.Status == "held" {
			return result("ok")
		}
		if p.Status != "quoted" || t.Status != "scheduled" {
			return result("conflict")
		}
		r := contact(call, "warehouse", wire.Command{Op: "reserve", ID: "R~" + c.ID, SKU: p.SKU, Site: t.Site, Units: p.Units})
		// R~ reservations belong exclusively to this component. After a lost
		// reply only our own reservation or dispatch can have advanced it.
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
		p.Status = "held"
	case "install":
		if p.Status == "installed" {
			return result("ok")
		}
		if p.Status != "held" {
			return result("conflict")
		}
		if code := s.checkVisit(t, c.Actor); code != "ok" {
			return result(code)
		}
		r := contact(call, "warehouse", wire.Command{Op: "dispatch", ID: "R~" + c.ID})
		if r.Code != "ok" && r.Code != "conflict" {
			return r
		}
		p.Status = "installed"
	}
	return result("ok")
}
