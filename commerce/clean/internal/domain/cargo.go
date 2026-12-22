package domain

type Cargo struct {
	Trip, SKU, Kind, Status             string
	Units, PieceWeight, Price, Promised int
	Damaged, Accepted, Discharge        int
	Checker, Decision, Tester           string
	Freight                             int
	Claim                               string
}

func (c Cargo) Weight() int { return c.Units * c.PieceWeight }

// A manifest omits cancellations. Their records remain individually readable.
type Manifest map[string]*Cargo

func (j *Journey) Book(c *Cargo, origin, destination *Terminal, v Vehicle) Fault {
	if j.Status != "planned" {
		return Conflict
	}
	if !validLoadKind(c.Kind) {
		return Invalid
	}
	if c.Kind == "cold" && (!origin.Supports(c.Kind) || !destination.Supports(c.Kind) || v.Kind != "cold") {
		return "temperature"
	}
	if c.Units < 1 || c.Units > 10000 || c.PieceWeight < 1 || c.PieceWeight > 1000 || c.Price < 1 || c.Price > 100000 || c.Promised < j.Due || c.Promised > LastFleetDay {
		return Invalid
	}
	if c.Units > destination.Capacity || j.Weight+c.Weight() > v.Payload {
		return "capacity"
	}
	j.Weight += c.Weight()
	c.Status = "booked"
	return ""
}

func (j *Journey) Cancel(c *Cargo) Fault {
	if c.Status != "booked" {
		return Conflict
	}
	c.Status = "cancelled"
	j.Weight -= c.Weight()
	return ""
}

func (c *Cargo) Commit() Fault {
	if c.Status != "booked" && c.Status != "committed" {
		return Conflict
	}
	c.Status = "committed"
	return ""
}

type Handling struct{ Capacity, Unloaded int }

func (t Terminal) Handling(day int) Handling { return Handling{t.Capacity, t.Unloaded[day]} }
func (h Handling) Remaining() int            { return h.Capacity - h.Unloaded }

func (c *Cargo) Unload(j *Journey, t *Terminal, today int, actor string, damaged int) Fault {
	if c.Status != "awaiting" {
		return Conflict
	}
	if actor == j.Driver || actor == j.Receiver {
		return Forbidden
	}
	if damaged < 0 || damaged > c.Units {
		return Invalid
	}
	if t.Handling(today).Remaining() < c.Units {
		return "capacity"
	}
	t.Unloaded[today] += c.Units
	c.Damaged, c.Discharge, c.Checker = damaged, today, actor
	if c.Kind == "cold" && j.Climate.Excursions > 0 {
		c.Status = "quarantined"
	} else {
		c.inspect()
	}
	return ""
}

func (c *Cargo) Test(j *Journey, actor, decision string) Fault {
	if c.Status != "quarantined" {
		return Conflict
	}
	if actor == j.Driver || actor == j.Receiver || actor == c.Checker {
		return Forbidden
	}
	if decision != "destroy" && decision != "salvage" {
		return Invalid
	}
	c.Decision, c.Tester = decision, actor
	c.inspect()
	return ""
}

func (c *Cargo) inspect() {
	if c.Decision != "destroy" {
		c.Accepted = c.Units - c.Damaged
	}
	c.Status = "inspected"
	if c.Accepted == 0 {
		c.Status = "lost"
	}
}
