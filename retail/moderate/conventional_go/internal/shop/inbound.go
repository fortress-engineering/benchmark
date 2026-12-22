package shop

import "orders/internal/forms"

// Only accepted units are inventory. No other receipt operation credits stock.
func (s *Store) purchase(c Command) string {
	if c.Actor == "" {
		return "forbidden"
	}
	p, found := s.Purchases[c.PO]
	if c.Op == "purchase" {
		if c.Role != "buyer" {
			return "forbidden"
		}
		if _, ok := s.Products[c.SKU]; !ok {
			return "unknown_product"
		}
		if c.PO == "" || c.Supplier == "" || c.Units < 1 || c.Units > 1_000_000 || c.Price < 1 || c.Price > 1_000_000 {
			return "invalid"
		}
		if found {
			return "duplicate"
		}
		if s.Purchases == nil {
			s.Purchases = make(map[string]forms.Purchase)
			s.Lots = make(map[string]forms.Lot)
		}
		s.Purchases[c.PO] = forms.Purchase{Buyer: c.Actor, SKU: c.SKU, Supplier: c.Supplier, Units: c.Units, Price: c.Price, Status: "draft"}
		return "ok"
	}
	if !found {
		return "unknown_purchase"
	}
	switch c.Op {
	case "authorize", "void":
		if c.Role != "manager" || c.Actor == p.Buyer {
			return "forbidden"
		}
		if p.Status != "draft" && !(c.Op == "void" && p.Status == "approved" && p.Received == 0) {
			return "conflict"
		}
		p.Status = "approved"
		p.Approver = c.Actor
		if c.Op == "void" {
			p.Status = "void"
		}
	case "receive":
		if c.Role != "receiving" {
			return "forbidden"
		}
		if p.Status != "approved" {
			return "conflict"
		}
		if c.Lot == "" || c.Units <= 0 || c.Units > p.Units-p.Received {
			return "invalid"
		}
		if _, exists := s.Lots[c.Lot]; exists {
			return "duplicate"
		}
		s.Lots[c.Lot] = forms.Lot{PO: c.PO, Receiver: c.Actor, Units: c.Units}
		p.Received += c.Units
	case "grade":
		if c.Role != "quality" {
			return "forbidden"
		}
		lot, ok := s.Lots[c.Lot]
		if !ok || lot.PO != c.PO {
			return "unknown_lot"
		}
		if lot.Receiver == c.Actor {
			return "forbidden"
		}
		if lot.Inspector != "" {
			return "conflict"
		}
		if c.Units < 0 || c.Units > lot.Units {
			return "invalid"
		}
		if c.Units > 0 && s.Apply(Command{Op: "restock", SKU: p.SKU, Units: c.Units}) != "ok" {
			return "capacity"
		}
		lot.Inspector, lot.Accepted = c.Actor, c.Units
		s.Lots[c.Lot] = lot
		p.Accepted += c.Units
		p.Rejected += lot.Units - c.Units
		if p.Accepted+p.Rejected == p.Units {
			p.Status = "graded"
		}
	case "invoice":
		if c.Role != "payables" {
			return "forbidden"
		}
		if p.Status != "graded" {
			return "conflict"
		}
		if c.Bill == "" || p.Accepted*p.Price != c.Amount {
			return "mismatch"
		}
		for _, other := range s.Purchases {
			if other.Supplier == p.Supplier && other.Bill == c.Bill {
				return "duplicate"
			}
		}
		p.Invoiced, p.Bill, p.Status = c.Amount, c.Bill, "invoiced"
	case "settle":
		if c.Role != "treasury" || c.Actor == p.Buyer || c.Actor == p.Approver {
			return "forbidden"
		}
		if p.Status != "invoiced" {
			return "conflict"
		}
		p.Status = "settled"
	}
	s.Purchases[c.PO] = p
	return "ok"
}
