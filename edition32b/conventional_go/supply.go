package main

import "network/wire"

type supplyState struct {
	Today        int
	Vendors      map[string]*vendor
	Agreements   map[string]*agreement
	Plans        map[string]*replenishmentPlan
	Tenders      map[string]*tender
	Quotes       map[string]*quote
	Purchases    map[string]*purchase
	Slots        map[string]*appointment
	Consignments map[string]*consignment
	Invoices     map[string]*invoice
}

func supply(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := &supplyState{
		Today:        1,
		Vendors:      make(map[string]*vendor),
		Agreements:   make(map[string]*agreement),
		Plans:        make(map[string]*replenishmentPlan),
		Tenders:      make(map[string]*tender),
		Quotes:       make(map[string]*quote),
		Purchases:    make(map[string]*purchase),
		Slots:        make(map[string]*appointment),
		Consignments: make(map[string]*consignment),
		Invoices:     make(map[string]*invoice),
	}
	restore(previous, s)
	return commit(previous, s, s.execute(c, call))
}

func (s *supplyState) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today || c.Day > 365000 {
			return result("stale")
		}
		s.Today = c.Day
		return result("ok")
	case "supplier":
		return s.addVendor(c)
	case "suspend", "reinstate", "revise", "partner", "aging", "quality":
		return s.handleVendor(c)
	case "terms":
		return s.addAgreement(c)
	case "agreement", "rescind":
		return s.handleAgreement(c)
	case "plan":
		return s.addPlan(c)
	case "survey", "forecast":
		return s.handlePlan(c, call)
	case "solicit":
		return s.solicit(c)
	case "withdraw", "rank", "tender":
		return s.handleTender(c)
	case "bid":
		return s.bid(c)
	case "award":
		return s.award(c)
	case "purchase", "terminate":
		return s.handlePurchase(c)
	case "slot":
		return s.addSlot(c)
	case "window":
		slot := s.Slots[c.ID]
		if slot == nil {
			return result("missing")
		}
		return row(c.ID, slot.Site, slot.Day, slot.Capacity, slot.Remaining)
	case "book":
		return s.bookConsignment(c)
	case "inbound", "arrive", "accept", "putaway":
		return s.handleConsignment(c, call)
	case "invoice":
		return s.submitInvoice(c)
	case "bill", "resolve", "approve", "remit", "clear":
		return s.handleInvoice(c, call)
	default:
		return result("unknown")
	}
}
