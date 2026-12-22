package core

import "orders/internal/forms"

// Store side applies the order, optional lot and accepted units together.
type Procurement interface {
	HasBill(supplier, bill string) bool
	Post(po string, p forms.Purchase, lot string, receipt forms.Lot, stock int)
}

func (s service) procure(c Command, d State) string {
	if c.Actor == "" {
		return "forbidden"
	}
	p, exists := d.Purchases[c.PO]
	if c.Op == "purchase" {
		_, listed := d.Products[c.SKU]
		switch {
		case c.Role != "buyer":
			return "forbidden"
		case !listed:
			return "unknown_product"
		case c.Supplier == "" || c.PO == "" || c.Price < 1 || c.Price > 1000000 || c.Units < 1 || c.Units > 1000000:
			return "invalid"
		case exists:
			return "duplicate"
		}
		p = forms.Purchase{Units: c.Units, Price: c.Price, SKU: c.SKU, Supplier: c.Supplier, Buyer: c.Actor, Status: "draft"}
	} else {
		if !exists {
			return "unknown_purchase"
		}
		role := map[string]string{"authorize": "manager", "void": "manager", "receive": "receiving", "grade": "quality", "invoice": "payables", "settle": "treasury"}[c.Op]
		if role != c.Role {
			return "forbidden"
		}
		switch c.Op {
		case "authorize", "void":
			if c.Actor == p.Buyer {
				return "forbidden"
			}
			if p.Status != "draft" && (c.Op != "void" || p.Status != "approved" || p.Received != 0) {
				return "conflict"
			}
			p.Approver = c.Actor
			p.Status = map[string]string{"authorize": "approved", "void": "void"}[c.Op]
		case "receive", "grade":
			return s.deliverLot(c, d, p)
		case "invoice":
			if p.Status != "graded" {
				return "conflict"
			}
			if c.Amount != p.Accepted*p.Price || c.Bill == "" {
				return "mismatch"
			}
			if s.store.HasBill(p.Supplier, c.Bill) {
				return "duplicate"
			}
			p.Status = "invoiced"
			p.Invoiced = c.Amount
			p.Bill = c.Bill
		case "settle":
			if c.Actor == p.Approver || c.Actor == p.Buyer {
				return "forbidden"
			}
			if p.Status != "invoiced" {
				return "conflict"
			}
			p.Status = "settled"
		}
	}
	s.store.Post(c.PO, p, "", forms.Lot{}, 0)
	return "ok"
}
func (s service) deliverLot(c Command, d State, p forms.Purchase) string {
	lot, exists := d.Lots[c.Lot]
	added := 0
	if c.Op == "receive" {
		if p.Status != "approved" {
			return "conflict"
		}
		if c.Lot == "" || c.Units < 1 || c.Units > p.Units-p.Received {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		lot = forms.Lot{PO: c.PO, Receiver: c.Actor, Units: c.Units}
		p.Received += c.Units
	} else {
		switch {
		case !exists || lot.PO != c.PO:
			return "unknown_lot"
		case c.Actor == lot.Receiver:
			return "forbidden"
		case lot.Inspector != "":
			return "conflict"
		case c.Units < 0 || c.Units > lot.Units:
			return "invalid"
		case c.Units > 1_000_000-s.store.Received(p.SKU):
			return "capacity"
		}
		added = c.Units
		lot.Accepted = added
		lot.Inspector = c.Actor
		p.Accepted += added
		p.Rejected += lot.Units - added
		if p.Accepted+p.Rejected == p.Units {
			p.Status = "graded"
		}
	}
	s.store.Post(c.PO, p, c.Lot, lot, added)
	return "ok"
}
