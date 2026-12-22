// Package relief owns the grant lifecycle and its separation of duties.
package relief

import "network/decision"

// Mandate captures the parties and limits of a verified remedy.
type Mandate struct {
	Incident, Notice, Reporter, Coordinator, Owner string
	Cap                                            int
}
type Grant struct {
	Mandate
	Amount, Period   int
	Status, Approver string
}
type Grants map[string]*Grant

func (g Grants) Propose(id string, m Mandate, actor string, amount int) decision.Code {
	if g[id] != nil {
		return decision.Duplicate
	}
	for _, prior := range g {
		if prior.Notice == m.Notice {
			return decision.Duplicate
		}
	}
	if m.Coordinator != actor {
		return decision.Forbidden
	}
	if amount < 1 || amount > m.Cap {
		return decision.Invalid
	}
	g[id] = &Grant{Mandate: m, Amount: amount, Status: "proposed"}
	return decision.OK
}

func (g *Grant) Approve(actor string) decision.Code {
	if g == nil {
		return decision.Missing
	}
	if g.Status != "proposed" {
		return decision.Conflict
	}
	if actor == g.Reporter || actor == g.Coordinator || actor == g.Owner {
		return decision.Forbidden
	}
	g.Status, g.Approver = "approved", actor
	return decision.OK
}

type Payment struct {
	Kind, Status, Originator string
	Amount, Period           int
}
type Merchant interface {
	Payout(id, approver string, amount int) decision.Code
	Payment(id string) (Payment, decision.Code)
}

func (g Grants) Issue(id string, m Merchant) decision.Code {
	grant := g[id]
	if grant == nil {
		return decision.Missing
	}
	if grant.Status == "issued" || grant.Status == "paid" {
		return decision.OK
	}
	if grant.Status != "approved" {
		return decision.Conflict
	}
	if d := m.Payout(id, grant.Approver, grant.Amount); d != decision.OK {
		return d
	}
	grant.Status = "issued"
	return decision.OK
}

func (g Grants) Settle(id string, m Merchant) decision.Code {
	grant := g[id]
	if grant == nil {
		return decision.Missing
	}
	if grant.Status == "paid" {
		return decision.OK
	}
	if grant.Status != "issued" {
		return decision.Conflict
	}
	p, d := m.Payment(id)
	if d != decision.OK {
		return d
	}
	if p.Status != "settled" {
		return decision.Waiting
	}
	if p.Kind != "payout" || p.Amount != grant.Amount || p.Originator != grant.Approver {
		return decision.Disputed
	}
	grant.Status, grant.Period = "paid", p.Period
	return decision.OK
}

type Cost struct{ Proposed, Approved, Issued, Paid, Unprovided int }

func (c Cost) Pending() bool { return c.Proposed+c.Approved+c.Issued > 0 }

// Each grant covers exactly one remedy, even when it pays less than the cap.
func (g Grants) Cost(incident string, remedies, cap int) Cost {
	var c Cost
	for _, v := range g {
		if v.Incident != incident {
			continue
		}
		remedies--
		switch v.Status {
		case "proposed":
			c.Proposed += v.Amount
		case "approved":
			c.Approved += v.Amount
		case "issued":
			c.Issued += v.Amount
		case "paid":
			c.Paid += v.Amount
		}
	}
	c.Unprovided = remedies * cap
	return c
}
