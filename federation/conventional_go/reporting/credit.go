package reporting

import "network/wire"

type proposal struct {
	Agreement, Actor, Status string
	Amount, Revision         int
}

func (l *ledger) propose(c wire.Command) wire.Result {
	if l.Offers[c.ID] != nil {
		return result("duplicate")
	}
	a := l.Agreements[c.Ref]
	if a == nil {
		return result("missing")
	}
	if a.Status != "active" {
		return result("conflict")
	}
	if c.Actor == l.Books[a.Book].Controller {
		return result("separation")
	}
	if !positive(c.Amount) || c.Amount >= a.Pricing.Current {
		return result("invalid")
	}
	l.Offers[c.ID] = &proposal{
		Agreement: c.Ref, Actor: c.Actor, Status: "proposed",
		Amount: c.Amount, Revision: a.Pricing.Revision,
	}
	return result("ok")
}

func (l *ledger) credit(c wire.Command) wire.Result {
	switch c.Op {
	case "roll":
		return l.roll(c.ID)
	case "revision":
		a := l.Agreements[c.ID]
		if a == nil {
			return result("missing")
		}
		p := a.Pricing
		return row(c.ID, p.Revision, p.Current, p.Original)
	case "propose":
		return l.propose(c)
	}
	offer := l.Offers[c.ID]
	if offer == nil {
		return result("missing")
	}
	if c.Op == "offer" {
		return row(c.ID, offer.Agreement, offer.Actor, offer.Amount, offer.Revision, offer.Status)
	}
	if offer.Status != "proposed" {
		return result("conflict")
	}
	if c.Op == "apply" && l.OpenCut != "" {
		return result("pending")
	}
	a := l.Agreements[offer.Agreement]
	if c.Actor != l.Books[a.Book].Controller {
		return result("denied")
	}
	if c.Op == "reject" {
		offer.Status = "rejected"
		return result("ok")
	}
	if offer.Revision != a.Pricing.Revision {
		return result("stale")
	}
	if !allocate(l.commitments(offer.Agreement), offer.Amount) {
		return result("small")
	}
	a.Pricing.Current = offer.Amount
	a.Pricing.Revision++
	offer.Status = "applied"
	return result("ok")
}
