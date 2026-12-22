// Package receiving owns the purchase and its physical and financial quantities.
package receiving

import "network/decision"

// Terms are captured once, even if the vendor later revises its payment days.
type Terms struct {
	Vendor, Quote, Awarder, Site, SKU       string
	Units, Price, Gross, Tax, Arrival, Days int
}
type Purchase struct {
	Terms
	Status                            string
	Planned, Received, Invoiced, Paid int
}

func Order(terms Terms) *Purchase { return &Purchase{Terms: terms, Status: "ordered"} }

func (p *Purchase) ordered() decision.Code {
	if p == nil {
		return decision.Missing
	}
	if p.Status != "ordered" {
		return decision.Conflict
	}
	return decision.OK
}
func (p *Purchase) Terminate(actor string) decision.Code {
	if d := p.ordered(); d != decision.OK {
		return d
	}
	if p.Planned != 0 {
		return decision.Conflict
	}
	if p.Awarder != actor {
		return decision.Forbidden
	}
	p.Status = "terminated"
	return decision.OK
}

// Split before multiplying so even a large award needs only a bounded
// product of unit counts for the fractional part of its tax.
func (p Purchase) cumulativeTax(units int) int {
	return p.Tax/p.Units*units + (p.Tax%p.Units)*units/p.Units
}

func (p *Purchase) allocate(units int) (gross, tax int) {
	tax = p.cumulativeTax(p.Planned+units) - p.cumulativeTax(p.Planned)
	p.Planned += units
	return units*p.Price + tax, tax
}

func (p *Purchase) stock(units int) {
	p.Received += units
	if p.Received == p.Units {
		p.Status = "delivered"
	}
}
func (p *Purchase) Invoice(units int) {
	if units <= 0 || p.Invoiced+units > p.Received {
		panic("invoice exceeds receipts")
	}
	p.Invoiced += units
}

// Settle reports completion only on the last settlement.
func (p *Purchase) Settle(units int) bool {
	if units <= 0 || p.Paid+units > p.Invoiced {
		panic("settlement exceeds invoices")
	}
	p.Paid += units
	if p.Paid != p.Units {
		return false
	}
	p.Status = "complete"
	return true
}
