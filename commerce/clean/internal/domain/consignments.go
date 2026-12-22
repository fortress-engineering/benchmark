package domain

type Appointment struct {
	Site                     string
	Day, Capacity, Remaining int
}

type Consignment struct {
	Purchase, Appointment, Status, Clerk, Checker string
	Units, Gross, Tax, Arrived, Late              int
}

func (p *Purchase) Schedule(c *Consignment, slot *Appointment, today int) Fault {
	if slot.Site != p.Site {
		return "mismatch"
	}
	if slot.Day < today {
		return "late"
	}
	if c.Units <= 0 {
		return Invalid
	}
	if c.Units > p.Units-p.Planned {
		return Shortage
	}
	if c.Units > slot.Remaining {
		return "capacity"
	}
	c.Tax = p.cumulativeTax(p.Planned+c.Units) - p.cumulativeTax(p.Planned)
	c.Gross = c.Units*p.Price + c.Tax
	c.Status = "scheduled"
	p.Planned += c.Units
	slot.Remaining -= c.Units
	return ""
}

func (c *Consignment) Arrive(actor string, today int, slot Appointment, p Purchase) Fault {
	if c.Status != "scheduled" {
		return Conflict
	}
	if today < slot.Day {
		return "early"
	}
	if actor == p.Awarder {
		return Forbidden
	}
	c.Arrived, c.Late = today, max(0, today-p.Arrival)
	c.Status, c.Clerk = "received", actor
	return ""
}

func (c *Consignment) Accept(actor string) Fault {
	if c.Status != "received" {
		return Conflict
	}
	if actor == c.Clerk {
		return Forbidden
	}
	c.Status, c.Checker = "cleared", actor
	return ""
}

func (c *Consignment) Stock(p *Purchase) {
	c.Status = "stocked"
	p.Received += c.Units
	if p.Received == p.Units {
		p.Status = "delivered"
	}
}
