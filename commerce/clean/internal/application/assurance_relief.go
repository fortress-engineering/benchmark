package application

import "network/internal/domain"

func (a *Assurance) relief(c Command, p ReliefPayments) domain.Fault {
	g := a.Grants[c.ID]
	if c.Op == "relief" {
		if g != nil {
			return duplicate
		}
		n := a.Notices[c.Ref]
		if n == nil {
			return missing
		}
		grant, f := n.Relief(*a.Incidents[n.Incident], c.ID, c.Ref, c.Actor, c.Amount)
		if f == "" {
			a.Grants[c.ID] = grant
		}
		return f
	}
	if g == nil {
		return missing
	}
	switch c.Op {
	case "approve":
		n := a.Notices[g.Notice]
		return g.Approve(*a.Incidents[n.Incident], n.Owner, c.Actor)
	case "issue":
		if g.Status == "issued" || g.Status == "paid" {
			return ""
		}
		if g.Status != "approved" {
			return domain.Conflict
		}
		if f := p.Payout(c.ID, g.Approver, g.Amount); f != "" && f != duplicate {
			return f
		}
		g.Status = "issued"
		return ""
	case "settle":
		if g.Status == "paid" {
			return ""
		}
		if g.Status != "issued" {
			return domain.Conflict
		}
		kind, status, origin, amount, posted, f := p.Payment(c.ID)
		if f != "" {
			return f
		}
		return g.Settle(kind, status, origin, amount, posted)
	}
	return unknown
}
