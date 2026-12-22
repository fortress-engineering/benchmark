package application

import "network/internal/domain"

type SupplyCommand struct {
	Command
	Key string
}

type Supply struct {
	Today      int
	Vendors    map[string]*domain.Supplier
	Agreements map[string]*domain.Agreement
	Plans      map[string]*domain.Plan
	Tenders    map[string]*domain.Tender
	Quotes     map[string]*domain.Quote
	Purchases  map[string]*domain.Purchase
	Slots      map[string]*domain.Appointment
	Loads      map[string]*domain.Consignment
	Bills      map[string]*domain.Invoice
}

func NewSupply() *Supply {
	return &Supply{
		Today:      1,
		Vendors:    make(map[string]*domain.Supplier),
		Agreements: make(map[string]*domain.Agreement),
		Plans:      make(map[string]*domain.Plan),
		Tenders:    make(map[string]*domain.Tender),
		Quotes:     make(map[string]*domain.Quote),
		Purchases:  make(map[string]*domain.Purchase),
		Slots:      make(map[string]*domain.Appointment),
		Loads:      make(map[string]*domain.Consignment),
		Bills:      make(map[string]*domain.Invoice),
	}
}

func (s *Supply) Handle(c SupplyCommand, stock Inventory, cash Payables) Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today || c.Day > 365000 {
			return outcome("stale")
		}
		s.Today = c.Day
		return Result{}
	case "supplier", "suspend", "reinstate", "revise", "terms", "rescind":
		return outcome(s.catalog(c.Command))
	case "plan", "survey", "solicit":
		return outcome(s.planning(c.Command, stock))
	case "bid":
		return outcome(s.bid(c))
	case "award":
		return outcome(s.award(c.Command))
	case "withdraw":
		t := s.Tenders[c.ID]
		if t == nil {
			return outcome(missing)
		}
		return outcome(t.Withdraw(c.Actor, s.Plans[t.Plan]))
	case "terminate":
		p := s.Purchases[c.ID]
		if p == nil {
			return outcome(missing)
		}
		return outcome(p.Terminate(c.Actor, s.Vendors[p.Vendor]))
	case "slot":
		return outcome(s.slot(c.Command))
	case "book":
		return outcome(s.schedule(c))
	case "arrive", "accept", "putaway":
		return outcome(s.receive(c.Command, stock))
	case "invoice":
		return outcome(s.invoice(c.Command))
	case "resolve", "approve", "remit", "clear":
		return outcome(s.settlement(c.Command, cash))
	default:
		return s.querySupply(c.Command)
	}
}
