package application

import "network/internal/domain"

type CountStock interface {
	Baseline(site, sku string) (saleable, reserved int, status string, fault domain.Fault)
	Adjust(id string, a domain.StockAdjustment) domain.Fault
}

func (o *CountingOffice) open(c Command, stock CountStock) domain.Fault {
	if o.Sheets[c.ID] != nil {
		return duplicate
	}
	line := o.Lines[c.Ref]
	if line == nil {
		return missing
	}
	if line.Open != "" {
		return "busy"
	}
	before, reserved, status, f := stock.Baseline(line.Site, line.SKU)
	if f != "" {
		return f
	}
	if status != "open" {
		return "frozen"
	}
	o.Sheets[c.ID] = &domain.CountSheet{
		Line: c.Ref, Planner: c.Actor, Status: "counting", Opened: o.Today,
		Before: before, Reserved: reserved, Bins: make(map[string]*domain.CountBin),
	}
	line.Open = c.ID
	return ""
}

func (o *CountingOffice) review(c Command, stock CountStock) domain.Fault {
	s := o.Sheets[c.ID]
	if s == nil {
		return missing
	}
	line := o.Lines[s.Line]
	p := o.Policies[line.Policy]
	switch c.Op {
	case "submit":
		return s.Submit(c.Actor, *p)
	case "investigate":
		return s.Investigate(c.Actor, c.Kind)
	case "approve":
		return s.Approve(c.Actor)
	case "abandon":
		if f := s.Abandon(c.Actor); f != "" {
			return f
		}
		line.Open = ""
		return ""
	case "post":
		return o.post(c.ID, s, line, p.Interval, stock)
	}
	return unknown
}

func (o *CountingOffice) post(id string, s *domain.CountSheet, line *domain.CountLine, interval int, stock CountStock) domain.Fault {
	if s.Status == "applied" {
		return ""
	}
	if s.Status != "approved" {
		return domain.Conflict
	}
	a := domain.StockAdjustment{Site: line.Site, SKU: line.SKU, Before: s.Before, Reserved: s.Reserved, After: s.Actual, Actor: s.Supervisor}
	switch f := stock.Adjust(id, a); f {
	case "":
		line.Apply(s, o.Today, interval)
	case "stale":
		// Only a definitive refusal permits the planner to discard an approved intent.
		s.Status = "obsolete"
	default:
		return f
	}
	return ""
}
