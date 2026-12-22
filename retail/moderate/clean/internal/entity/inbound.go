package entity

import "orders/internal/forms"

// Inbound checks purchasing invariants. Credit is an all-or-nothing stock admission.
type Inbound struct{ journal forms.Supply }

func (i Inbound) View() forms.Supply { return i.journal }
func (i *Inbound) Open(id, buyer, sku, supplier string, qty, price int) string {
	if id == "" || supplier == "" || qty <= 0 || qty > 1000000 || price <= 0 || price > 1000000 {
		return "invalid"
	}
	if _, exists := i.journal.Purchases[id]; exists {
		return "duplicate"
	}
	if i.journal.Purchases == nil {
		i.journal = forms.Supply{Purchases: map[string]forms.Purchase{}, Lots: map[string]forms.Lot{}}
	}
	i.journal.Purchases[id] = forms.Purchase{SKU: sku, Supplier: supplier, Buyer: buyer, Units: qty, Price: price, Status: "draft"}
	return "ok"
}
func (i Inbound) Approve(id, user string, void bool) string {
	p := i.journal.Purchases[id]
	if p.Buyer == user {
		return "forbidden"
	}
	cancellable := void && p.Status == "approved" && p.Received == 0
	if !cancellable && p.Status != "draft" {
		return "conflict"
	}
	p.Approver = user
	if void {
		p.Status = "void"
	} else {
		p.Status = "approved"
	}
	i.journal.Purchases[id] = p
	return "ok"
}
func (i Inbound) Deliver(id, user, key string, n int) string {
	p := i.journal.Purchases[id]
	if p.Status != "approved" {
		return "conflict"
	}
	if key == "" || n < 1 || n > p.Units-p.Received {
		return "invalid"
	}
	if _, found := i.journal.Lots[key]; found {
		return "duplicate"
	}
	i.journal.Lots[key] = forms.Lot{PO: id, Units: n, Receiver: user}
	p.Received += n
	i.journal.Purchases[id] = p
	return "ok"
}
func (i Inbound) Grade(id, user, key string, n int, credit func(string, int) bool) string {
	lot, found := i.journal.Lots[key]
	if !found || lot.PO != id {
		return "unknown_lot"
	}
	if user == lot.Receiver {
		return "forbidden"
	}
	if lot.Inspector != "" {
		return "conflict"
	}
	if n < 0 || n > lot.Units {
		return "invalid"
	}
	p := i.journal.Purchases[id]
	if n > 0 && !credit(p.SKU, n) {
		return "capacity"
	}
	p.Accepted += n
	p.Rejected += lot.Units - n
	if p.Units == p.Accepted+p.Rejected {
		p.Status = "graded"
	}
	lot.Inspector = user
	lot.Accepted = n
	i.journal.Purchases[id] = p
	i.journal.Lots[key] = lot
	return "ok"
}
func (i Inbound) Match(id, bill string, amount int) string {
	p := i.journal.Purchases[id]
	if p.Status != "graded" {
		return "conflict"
	}
	if bill == "" || amount != p.Price*p.Accepted {
		return "mismatch"
	}
	for _, invoice := range i.journal.Purchases {
		if invoice.Supplier == p.Supplier && invoice.Bill == bill {
			return "duplicate"
		}
	}
	p.Status = "invoiced"
	p.Bill = bill
	p.Invoiced = amount
	i.journal.Purchases[id] = p
	return "ok"
}
func (i Inbound) Settle(id, user string) string {
	p := i.journal.Purchases[id]
	if user == p.Buyer || user == p.Approver {
		return "forbidden"
	}
	if p.Status != "invoiced" {
		return "conflict"
	}
	p.Status = "settled"
	i.journal.Purchases[id] = p
	return "ok"
}
