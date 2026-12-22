package main

import "network/wire"

type merchantState struct {
	Orders    map[string]*order
	Returns   map[string]*returnCase
	Shipments map[string]*shipment

	Deposits               map[string]int
	Transfers              map[string]*transfer
	Cash, Reserved         int
	PostedGross, PostedTax int

	Period         int
	Lines          map[string]*statementLine
	Books          map[int]book
	Amendments     map[string]amendment
	AmendmentTotal int
}

func merchant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	m := &merchantState{
		Orders:     make(map[string]*order),
		Returns:    make(map[string]*returnCase),
		Shipments:  make(map[string]*shipment),
		Deposits:   make(map[string]int),
		Transfers:  make(map[string]*transfer),
		Period:     1,
		Lines:      make(map[string]*statementLine),
		Books:      make(map[int]book),
		Amendments: make(map[string]amendment),
	}
	restore(previous, m)
	return commit(previous, m, m.execute(c, call))
}

func (m *merchantState) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "order":
		return m.importOrder(c)
	case "entitlement":
		return m.entitlement(c.ID)
	case "request":
		return m.request(c)
	case "collect":
		return m.collect(c.ID, call)
	case "confirm":
		return m.confirm(c.ID, c.Actor, call)
	case "return":
		return m.returnDetails(c.ID, c.Version)
	case "label":
		return m.label(c)
	case "tender", "track", "shipment":
		return m.handleShipment(c, call)
	case "fund":
		return m.fund(c)
	case "refund", "payout":
		return m.hold(c)
	case "void", "authorize", "send", "reconcile", "reverse", "payment":
		return m.handleTransfer(c, call)
	case "balance":
		return row("cash", m.Cash, m.Reserved, m.Cash-m.Reserved, m.PostedGross, m.PostedTax, m.Period)
	case "statement":
		return m.importLine(c)
	case "match", "correct", "line":
		return m.handleLine(c)
	case "close":
		return m.closePeriod(c.Day)
	case "book":
		return m.readBook(c.Day, c.Version)
	case "amend":
		return m.amend(c)
	case "amendment":
		a, ok := m.Amendments[c.ID]
		if !ok {
			return result("missing")
		}
		return row(c.ID, a.Ref, a.OriginalPeriod, a.Amount, a.Actor, a.BookingPeriod)
	default:
		return result("unknown")
	}
}
