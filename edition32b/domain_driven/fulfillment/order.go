// Package fulfillment governs the exclusive choice between recall and dispatch.
package fulfillment

import "network/decision"

type Terms struct {
	Offer, Buyer, Site, SKU string
	Units, Gross, Tax       int
}
type Sale struct {
	Terms
	ID, Origin, Status, Picker, Invoice string
	ShippedDay, DeliveredDay            int
}

func Commit(id, origin string, t Terms) *Sale {
	return &Sale{Terms: t, ID: id, Origin: origin, Status: "committed"}
}
func (s *Sale) Choose(actor string, recall bool) decision.Code {
	if s == nil {
		return decision.Missing
	}
	if s.Status != "reserved" {
		return decision.Conflict
	}
	if actor == s.Origin {
		return decision.Forbidden
	}
	if recall {
		s.Status = "recalling"
	} else {
		s.Status, s.Picker = "picking", actor
	}
	return decision.OK
}
func (s *Sale) Bill(id, actor string) decision.Code {
	if s == nil {
		return decision.Missing
	}
	if s.Status != "exported" {
		return decision.Conflict
	}
	if s.Invoice != "" {
		return decision.Duplicate
	}
	if actor == s.Origin || actor == s.Picker {
		return decision.Forbidden
	}
	s.Invoice = id
	return decision.OK
}

type Logistics interface {
	Reserve(id string, t Terms) decision.Code
	Cancel(id string) decision.Code
	Dispatch(id string) decision.Code
	Route(id string, t Terms) decision.Code
	Delivered(id string) decision.Code
	Export(id string, t Terms) decision.Code
}

// Acknowledged retries leave dates and balances untouched. Only the first
// successful transition announces a change to the application.
func (s *Sale) advance(from, to string, send func() decision.Code) (bool, decision.Code) {
	if s == nil {
		return false, decision.Missing
	}
	if s.Status == to {
		return false, decision.OK
	}
	if s.Status != from {
		return false, decision.Conflict
	}
	if d := send(); d != decision.OK {
		return false, d
	}
	s.Status = to
	return true, decision.OK
}
func (s *Sale) Allocate(p Logistics) decision.Code {
	_, d := s.advance("committed", "reserved", func() decision.Code { return p.Reserve(s.ID, s.Terms) })
	return d
}
func (s *Sale) Cancel(p Logistics) (bool, decision.Code) {
	return s.advance("recalling", "cancelled", func() decision.Code { return p.Cancel(s.ID) })
}
func (s *Sale) Ship(p Logistics, today int) decision.Code {
	changed, d := s.advance("picking", "shipped", func() decision.Code { return p.Dispatch(s.ID) })
	if changed {
		s.ShippedDay = today
	}
	return d
}
func (s *Sale) Route(p Logistics) decision.Code {
	_, d := s.advance("shipped", "moving", func() decision.Code { return p.Route(s.ID, s.Terms) })
	return d
}
func (s *Sale) Prove(p Logistics, today int) decision.Code {
	changed, d := s.advance("moving", "delivered", func() decision.Code { return p.Delivered(s.ID) })
	if changed {
		s.DeliveredDay = today
	}
	return d
}
func (s *Sale) Export(p Logistics) decision.Code {
	_, d := s.advance("delivered", "exported", func() decision.Code { return p.Export(s.ID, s.Terms) })
	return d
}
