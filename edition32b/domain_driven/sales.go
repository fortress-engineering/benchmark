package main

import (
	"network/decision"
	"network/exchange"
	"network/fulfillment"
	"network/quoting"
	"network/receivables"
	"network/wire"
)

func init() { wire.Register("sales", sales) }

type salesOffice struct {
	Today   int
	Market  exchange.Market
	Catalog quoting.Catalog
	Orders  map[string]*fulfillment.Sale
	Ledger  receivables.Ledger
}

func sales(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	o := salesOffice{Today: 1, Market: exchange.New(), Catalog: quoting.New(), Orders: map[string]*fulfillment.Sale{}, Ledger: receivables.New()}
	restore(previous, &o)
	if r, ok := o.read(c); ok {
		return previous, r
	}
	d := o.execute(c, salesGateway{gateway{call}})
	return commit(previous, &o, answer(d))
}

func (o *salesOffice) execute(c wire.Command, peer salesGateway) decision.Code {
	id, today := c.ID, o.Today
	l, q, s := o.Ledger, o.Catalog, o.Orders[id]
	switch c.Op {
	case "clock":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		o.Today = c.Day
		return decision.OK
	case "customer":
		return l.Enroll(id, c.Kind, c.Amount, c.Day)
	case "block", "release":
		return l.Buyers[id].SetBlocked(c.Op == "block")
	case "limit":
		return l.Buyers[id].Revise(c.Amount)
	case "rate":
		return o.Market.Publish(id, c.Kind, c.Amount)
	case "tariff":
		return q.List(id, quoting.Tariff{SKU: c.SKU, Currency: c.Kind, Price: c.Amount, Minimum: c.Units, Expiry: c.Day}, today)
	case "retire":
		return q.Tariffs[id].Retire()
	case "deal":
		deal := quoting.Deal{Buyer: c.Ref, SKU: c.SKU, Price: c.Amount, Units: c.Units, Expiry: c.Day}
		return q.Negotiate(id, deal, l.Buyers[c.Ref].Eligible(), today)
	case "promotion":
		return q.Promote(id, quoting.Promotion{SKU: c.SKU, Currency: c.Kind, Allowance: c.Amount, Rate: c.Tax, Expiry: c.Day}, today)
	case "quote":
		b := l.Buyers[c.Ref]
		var rate exchange.Rate
		if b != nil {
			rate = o.Market.Spot(b.Currency)
		}
		request := quoting.Request{Buyer: c.Ref, SKU: c.SKU, Site: c.Site, Units: c.Units, Promo: c.Key, TaxRate: c.Tax, Expiry: c.Day}
		return q.Quote(id, request, b.Eligible(), rate, today)
	case "abandon":
		return q.Offers[id].Abandon()
	case "sale":
		return o.confirm(id, c.Ref, c.Actor)
	case "allocate":
		return s.Allocate(peer)
	case "recall", "pick":
		return s.Choose(c.Actor, c.Op == "recall")
	case "cancel":
		return o.cancel(s, peer)
	case "ship":
		return s.Ship(peer, today)
	case "route":
		return s.Route(peer)
	case "prove":
		return s.Prove(peer, today)
	case "export":
		return s.Export(peer)
	case "bill":
		return o.bill(id, c.Ref, c.Actor)
	case "deposit":
		return l.Deposit(id, c.Ref, c.Actor, c.Amount)
	case "apply":
		return l.Apply(id, c.Ref, c.Key, c.Actor, c.Units, o.Market)
	case "chase":
		return l.Chase(id, c.Ref, c.Actor, c.Day, today)
	case "review":
		return l.Review(id, today)
	case "statement":
		return l.Seal(id, c.Ref, today)
	}
	return decision.Unknown
}

func (o salesOffice) confirm(id, ref, actor string) decision.Code {
	if o.Orders[id] != nil {
		return decision.Duplicate
	}
	a := o.Catalog.Offers[ref]
	if d := a.OpenOn(o.Today); d != decision.OK {
		return d
	}
	if d := o.Ledger.CheckStanding(a.Buyer, o.Today); d != decision.OK {
		return d
	}
	if d := o.Catalog.Win(a); d != decision.OK {
		return d
	}
	if d := o.Ledger.Buyers[a.Buyer].Commit(a.Base); d != decision.OK {
		return d
	}
	o.Orders[id] = fulfillment.Commit(id, actor, fulfillment.Terms{Offer: ref, Buyer: a.Buyer, Site: a.Site, SKU: a.SKU, Units: a.Units, Gross: a.Gross, Tax: a.Tax})
	return decision.OK
}
func (o salesOffice) cancel(s *fulfillment.Sale, p fulfillment.Logistics) decision.Code {
	changed, d := s.Cancel(p)
	if changed {
		a := o.Catalog.Offers[s.Offer]
		o.Catalog.RestoreAllowances(a)
		o.Ledger.Buyers[s.Buyer].Relieve(a.Base)
	}
	return d
}
func (o salesOffice) bill(id, ref, actor string) decision.Code {
	if o.Ledger.Invoices[id] != nil {
		return decision.Duplicate
	}
	s := o.Orders[ref]
	if d := s.Bill(id, actor); d != decision.OK {
		return d
	}
	a := o.Catalog.Offers[s.Offer]
	o.Ledger.Issue(id, ref, s.Buyer, actor, s.Gross, a.Base, o.Today)
	return decision.OK
}
