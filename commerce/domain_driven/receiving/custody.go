package receiving

import "network/decision"

type Consignment struct {
	Purchase, Appointment, Status    string
	Units, Gross, Tax, Arrived, Late int
	Clerk, Checker                   string
}

func (s Schedule) Arrive(id, actor string, today int) decision.Code {
	c := s.Loads[id]
	if c == nil {
		return decision.Missing
	}
	if c.Status != "scheduled" {
		return decision.Conflict
	}
	if today < s.Windows[c.Appointment].Day {
		return "early"
	}
	p := s.Purchases[c.Purchase]
	if actor == p.Awarder {
		return decision.Forbidden
	}
	c.Status, c.Clerk = "received", actor
	c.Arrived, c.Late = today, max(0, today-p.Arrival)
	return decision.OK
}

func (c *Consignment) Accept(actor string) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "received" {
		return decision.Conflict
	}
	if actor == c.Clerk {
		return decision.Forbidden
	}
	c.Status, c.Checker = "cleared", actor
	return decision.OK
}

type Warehouse interface {
	Receive(id, site, sku string, units int) decision.Code
}

func (s Schedule) PutAway(id string, w Warehouse) decision.Code {
	c := s.Loads[id]
	if c == nil {
		return decision.Missing
	}
	if c.Status == "stocked" {
		return decision.OK
	}
	if c.Status != "cleared" {
		return decision.Conflict
	}
	p := s.Purchases[c.Purchase]
	if d := w.Receive(id, p.Site, p.SKU, c.Units); d != decision.OK {
		return d
	}
	c.Status = "stocked"
	p.stock(c.Units)
	return decision.OK
}

type Performance struct{ Stocked, Late, LateUnitDays, Outstanding int }

func (s Schedule) Quality(vendor string) Performance {
	var q Performance
	for _, p := range s.Purchases {
		if p.Vendor == vendor && p.Status != "terminated" {
			q.Outstanding += p.Units - p.Received
			q.Stocked += p.Received
		}
	}
	for _, c := range s.Loads {
		if c.Status == "stocked" && c.Late > 0 && s.Purchases[c.Purchase].Vendor == vendor {
			q.Late += c.Units
			q.LateUnitDays += c.Units * c.Late
		}
	}
	return q
}
