// Package equipment models fixed assets, prospective impairments and
// period accounting. Segment offsets count charges, not calendar months.
package equipment

type Asset struct {
	Project, Company, Unit, Controller, Status string
	Cost, Allocated, Commission                int
	Parts                                      []string
}

type Component struct {
	Asset, Status                        string
	Cost, Residual, Life                 int
	Book, Elapsed, Accumulated, Impaired int
	Segment                              Segment
	Charges                              map[int]Entry
	Pending                              bool
	Sale                                 Sale
}

type Entry struct{ Opening, Charge, Closing int }

type Segment struct{ Base, Offset, Length int }

func (c *Component) Commission() {
	c.Status, c.Book = "service", c.Cost
	c.Segment = Segment{Base: c.Cost, Length: c.Life}
	c.Charges = map[int]Entry{}
}

func (c *Component) InUse() bool { return c.Status == "service" || c.Status == "mature" }

func (c *Component) installment(elapsed int) int {
	s := c.Segment
	n := elapsed - s.Offset
	amount := s.Base - c.Residual
	return amount*(n+1)/s.Length - amount*n/s.Length
}

func (c *Component) Schedule(month int) map[int]int {
	if _, posted := c.Charges[month]; posted {
		month++
	}
	result := map[int]int{}
	for elapsed := c.Elapsed; elapsed < c.Life && month <= 1200; elapsed++ {
		result[month] = c.installment(elapsed)
		month++
	}
	return result
}

func (c *Component) Charge(month int) string {
	if _, posted := c.Charges[month]; c.Status != "service" || posted {
		return "conflict"
	}
	if c.Pending {
		return "pending"
	}
	expense := c.installment(c.Elapsed)
	c.Charges[month] = Entry{Opening: c.Book, Charge: expense, Closing: c.Book - expense}
	c.Book -= expense
	c.Accumulated += expense
	c.Elapsed++
	if c.Elapsed == c.Life {
		c.Status = "mature"
	}
	return ""
}

func (c *Component) Undo(month int, actor, controller string) string {
	if !c.InUse() {
		return "conflict"
	}
	e, ok := c.Charges[month]
	if !ok {
		return "missing"
	}
	if actor != controller {
		return "denied"
	}
	delete(c.Charges, month)
	c.Book = e.Opening
	c.Accumulated -= e.Charge
	c.Elapsed--
	c.Status = "service"
	return ""
}

func (c *Component) beforeAdjustment(month int) string {
	if _, posted := c.Charges[month]; posted {
		return "posted"
	}
	if c.Pending {
		return "pending"
	}
	return ""
}

type Assessment struct {
	Component, Status             string
	Month, Value, Remaining, Loss int
}

func (c *Component) Propose(a *Assessment, actor, controller string) string {
	if c.Status != "service" {
		return "conflict"
	}
	if reason := c.beforeAdjustment(a.Month); reason != "" {
		return reason
	}
	if actor != controller {
		return "denied"
	}
	if a.Value < c.Residual || a.Value > c.Book || a.Remaining < 1 || c.Elapsed+a.Remaining > 600 {
		return "invalid"
	}
	c.Pending = true
	a.Status = "proposed"
	return ""
}

func (a *Assessment) Decide(c *Component, actor, controller, decision string) string {
	if a.Status != "proposed" {
		return "conflict"
	}
	if actor == controller {
		return "separation"
	}
	switch decision {
	case "reject":
		a.Status = "rejected"
	case "approve":
		a.Status, a.Loss = "approved", c.Book-a.Value
		c.Impaired += a.Loss
		c.Book = a.Value
		c.Life = c.Elapsed + a.Remaining
		c.Segment = Segment{Base: a.Value, Offset: c.Elapsed, Length: a.Remaining}
	default:
		return "invalid"
	}
	c.Pending = false
	return ""
}

type Sale struct {
	Actor                 string
	Month, Proceeds, Gain int
}

func (c *Component) Dispose(month, proceeds int, actor, controller string) string {
	if !c.InUse() {
		return "conflict"
	}
	if reason := c.beforeAdjustment(month); reason != "" {
		return reason
	}
	if actor == controller {
		return "separation"
	}
	if proceeds < 0 || proceeds > 1000000 {
		return "invalid"
	}
	c.Sale = Sale{Actor: actor, Month: month, Proceeds: proceeds, Gain: proceeds - c.Book}
	c.Status = "disposed"
	return ""
}
