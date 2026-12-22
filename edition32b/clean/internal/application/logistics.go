package application

import "network/internal/domain"

func (m *Merchant) returns(c Command, receiving Receiving) domain.Fault {
	r := m.Returns[c.ID]
	switch c.Op {
	case "order":
		if m.Orders[c.ID] != nil {
			return duplicate
		}
		order := &domain.Order{SKU: c.SKU, Units: c.Units, Amount: c.Amount, Tax: c.Tax}
		if !order.Valid() {
			return domain.Invalid
		}
		m.Orders[c.ID] = order
		return ""
	case "request":
		req := domain.Request{Order: c.Ref, Site: c.Site, Units: c.Units, Requester: c.Actor}
		if r != nil {
			if req != r.Request {
				return domain.Conflict
			}
			return ""
		}
		order := m.Orders[c.Ref]
		if order == nil {
			return missing
		}
		allocated, f := order.Allocate(req)
		if f != "" {
			return f
		}
		m.Returns[c.ID] = allocated
		return ""
	}
	if r == nil {
		return missing
	}
	sku := m.Orders[r.Order].SKU
	if c.Op == "collect" {
		if r.Status != "authorized" {
			return ""
		}
		if label, ok := m.LabelFor[c.ID]; ok && m.Shipments[label].Status != "delivered" {
			return domain.Waiting
		}
		if f := receiving.Dock(c.ID, r.Expected(sku)); f != "" {
			return f
		}
		r.Status = "docked"
		return ""
	}
	if f := r.CanConfirm(c.Actor); f != "" {
		return f
	}
	receipt, f := receiving.Receipt(c.ID)
	if f != "" {
		return f
	}
	return r.Confirm(c.Actor, sku, receipt)
}

func (m *Merchant) shipping(c Command, carrier Shipping) domain.Fault {
	s := m.Shipments[c.ID]
	if c.Op == "label" {
		if s != nil {
			return duplicate
		}
		r := m.Returns[c.Ref]
		if r == nil {
			return missing
		}
		if r.Status != "authorized" {
			return domain.Conflict
		}
		if _, ok := m.LabelFor[c.Ref]; ok {
			return duplicate
		}
		m.Shipments[c.ID] = &domain.Shipment{ReturnID: c.Ref, Actor: c.Actor, Status: "planned"}
		m.LabelFor[c.Ref] = c.ID
		return ""
	}
	if s == nil {
		return missing
	}
	if c.Op == "tender" {
		if s.Status != "planned" {
			return ""
		}
		r := m.Returns[s.ReturnID]
		if f := carrier.Book(c.ID, s.ReturnID, r.Site, r.Units); f != "" {
			if f == "mismatch" || f == domain.Conflict {
				return domain.Disputed
			}
			return f
		}
		s.Status = "moving"
		return ""
	}
	switch s.Status {
	case "planned":
		return domain.Conflict
	case "delivered":
		return ""
	}
	if f := carrier.Track(c.ID); f != "" {
		return f
	}
	s.Status = "delivered"
	return ""
}
