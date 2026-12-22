package domain

const LastSubscriptionDay = 365000

type BillingCycle struct {
	Plan                     string
	Cycle, Start, End, Units int
	Daily                    map[int]int
}

type Subscription struct {
	Device, Order, Owner, Status, Next, Invoice string
	Stop                                        bool
	BillingCycle
}

func (s *Subscription) StartCycle(plan string, today, duration int) Fault {
	end := today + duration - 1
	if end >= LastSubscriptionDay {
		return "horizon"
	}
	s.BillingCycle = BillingCycle{Plan: plan, Cycle: s.Cycle + 1, Start: today, End: end, Daily: make(map[int]int)}
	s.Next, s.Status = "", "active"
	return ""
}

type MeterReading struct {
	Contract                       string
	Cycle, Day, Original, Adjusted int
}

type MeterCorrection struct {
	Event, Actor string
	Units        int
}

func (s *Subscription) Record(plan MeteredPlan, contract string, today, day, units int) (*MeterReading, Fault) {
	if s.Status != "active" {
		return nil, Conflict
	}
	if day < s.Start || day > s.End || day > today {
		return nil, "window"
	}
	if units < 1 || units > 1_000_000 {
		return nil, Invalid
	}
	if f := s.changeUsage(plan, day, units); f != "" {
		return nil, f
	}
	return &MeterReading{Contract: contract, Cycle: s.Cycle, Day: day, Original: units, Adjusted: units}, ""
}

func (s *Subscription) Correct(plan MeteredPlan, r *MeterReading, c MeterCorrection) Fault {
	if s.Status != "active" || s.Cycle != r.Cycle {
		return Conflict
	}
	if c.Actor == s.Owner {
		return Forbidden
	}
	if c.Units == 0 || c.Units < -1_000_000 || c.Units > 1_000_000 || r.Adjusted+c.Units < 0 {
		return Invalid
	}
	if f := s.changeUsage(plan, r.Day, c.Units); f != "" {
		return f
	}
	r.Adjusted += c.Units
	return ""
}

func (c *BillingCycle) changeUsage(plan MeteredPlan, day, delta int) Fault {
	total := c.Units + delta
	if total > maxMeteredUnits || total > plan.Included+plan.Bands[len(plan.Bands)-1].Upper {
		return "ceiling"
	}
	c.Units = total
	c.Daily[day] += delta
	return ""
}

func (s *Subscription) Bill(plan MeteredPlan, id, contract string, today int) (*CycleInvoice, Fault) {
	if s.Status != "active" {
		return nil, Conflict
	}
	if today <= s.End {
		return nil, "early"
	}
	price, f := plan.Price(s.Units)
	if f != "" {
		return nil, f
	}
	// The closed cycle accepts no more readings. Renewal starts a fresh daily ledger.
	invoice := &CycleInvoice{BillingCycle: s.BillingCycle, Price: price, Contract: contract, Owner: s.Owner, Due: today + 7, Status: "open"}
	s.Invoice, s.Status = id, "paused"
	if s.Stop {
		s.Status = "ended"
	}
	return invoice, ""
}
