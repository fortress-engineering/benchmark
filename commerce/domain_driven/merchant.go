package main

import (
	"network/decision"
	"network/reporting"
	"network/returns"
	"network/shipping"
	"network/treasury"
	"network/wire"
)

type business struct {
	Returns  returns.Portfolio
	Shipping shipping.Register
	Account  treasury.Account
	Books    reporting.Books
}

func merchant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	m := business{Returns: returns.New(), Shipping: shipping.New(), Account: treasury.New(), Books: reporting.New()}
	restore(previous, &m)
	if r, ok := m.read(c); ok {
		return previous, r
	}
	d := m.execute(c, gateway{call})
	return commit(previous, &m, answer(d))
}

func (m *business) execute(c wire.Command, peer gateway) decision.Code {
	a, b := &m.Account, &m.Books
	ledger := paymentHistory{a}
	switch c.Op {
	case "order":
		return m.Returns.Import(c.ID, c.SKU, c.Units, c.Amount, c.Tax)
	case "request":
		return m.Returns.Request(c.ID, returns.Request{Order: c.Ref, Site: c.Site, Units: c.Units, Requester: c.Actor})
	case "label":
		if m.Shipping.Labels[c.ID] != nil {
			return decision.Duplicate
		}
		claim := m.Returns.Claims[c.Ref]
		if d := claim.CanShip(); d != decision.OK {
			return d
		}
		return m.Shipping.Plan(c.ID, c.Actor, shipping.Parcel{Return: c.Ref, Site: claim.Site, Units: claim.Units})
	case "tender":
		return m.Shipping.Labels[c.ID].Tender(c.ID, peer)
	case "track":
		return m.Shipping.Labels[c.ID].Track(c.ID, peer)
	case "collect":
		return m.Returns.Claims[c.ID].Collect(c.ID, m.Shipping.AwaitingDelivery(c.ID), peer)
	case "confirm":
		return m.Returns.Claims[c.ID].Confirm(c.ID, c.Actor, peer)
	case "fund":
		return a.Fund(c.ID, c.Amount)
	case "payout":
		return a.Hold(c.ID, c.Actor, treasury.Obligation{Amount: c.Amount})
	case "refund":
		if a.Transfers[c.ID] != nil {
			return decision.Duplicate
		}
		v, d := m.Returns.Claims[c.Ref].Refund(c.Actor)
		if d != decision.OK {
			return d
		}
		return a.Hold(c.ID, c.Actor, treasury.Obligation{Return: c.Ref, Amount: v.Gross, Tax: v.Tax})
	case "authorize":
		return a.Transfers[c.ID].Authorize(c.Actor)
	case "void":
		if d := a.Void(c.ID, c.Actor); d != decision.OK {
			return d
		}
		if ref := a.Transfers[c.ID].Return; ref != "" {
			m.Returns.Claims[ref].Voided()
		}
		return decision.OK
	case "send", "reconcile":
		posted, d := a.Clear(c.ID, b.Period, c.Op == "reconcile", peer)
		if posted {
			if ref := a.Transfers[c.ID].Return; ref != "" {
				m.Returns.Claims[ref].Paid()
			}
		}
		return d
	case "reverse":
		if d := a.Reverse(c.ID, c.Actor, b.Period); d != decision.OK {
			return d
		}
		if ref := a.Transfers[c.ID].Return; ref != "" {
			m.Returns.Claims[ref].Restored()
		}
		return decision.OK
	case "statement":
		return b.Import(c.ID, c.Ref, c.Amount, c.Actor, ledger)
	case "match":
		return b.Lines[c.ID].Resolve(c.Actor, nil, b.Period, ledger)
	case "correct":
		return b.Lines[c.ID].Resolve(c.Actor, &c.Amount, b.Period, ledger)
	case "close":
		return b.Close(c.Day, ledger)
	case "amend":
		return b.Amend(c.ID, c.Ref, c.Day, c.Amount, c.Actor, ledger)
	}
	return decision.Unknown
}

// Translate the cash account into the narrower evidence used for close.
type paymentHistory struct{ account *treasury.Account }

func (h paymentHistory) Payment(id string) (reporting.Payment, bool) {
	t := h.account.Transfers[id]
	if t == nil {
		return reporting.Payment{}, false
	}
	return reporting.Payment{Amount: t.Amount, Posted: t.Posted, Originator: t.Originator, Approver: t.Approver, Ready: t.Status == "ready", Settled: t.Status == "settled"}, true
}

func (h paymentHistory) SettledIDs() []string {
	var ids []string
	for id, t := range h.account.Transfers {
		if t.Status == "settled" {
			ids = append(ids, id)
		}
	}
	return ids
}

func (h paymentHistory) Totals() reporting.Totals {
	a := h.account
	return reporting.Totals{Gross: a.PostedGross, Tax: a.PostedTax, Cash: a.Cash, Reserved: a.Reserved}
}
