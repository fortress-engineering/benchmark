package capital

// Start is the count of charges before the current estimate took effect.
// Reversing a charge never changes the estimate.
type Segment struct{ Base, Start, Length int }
type Entry struct{ Opening, Charge, Closing int }

func (c *Component) beginSegment(value, remaining int) {
	c.Segment = Segment{Base: value, Start: c.Elapsed, Length: remaining}
	c.Book = value
	c.Life = c.Elapsed + remaining
}

func (c *Component) expense(elapsed int) int {
	s := c.Segment
	n := elapsed - s.Start
	basis := s.Base - c.Residual
	return basis*(n+1)/s.Length - basis*n/s.Length
}

func (c *Component) inUse() bool {
	return c.Status == "service" || c.Status == "mature"
}

func (c *Component) Charge(month int) string {
	if c == nil {
		return "missing"
	}
	if c.Status != "service" {
		return "conflict"
	}
	if _, ok := c.Charges[month]; ok {
		return "conflict"
	}
	if c.pending() {
		return "pending"
	}
	amount := c.expense(c.Elapsed)
	c.Charges[month] = Entry{Opening: c.Book, Charge: amount, Closing: c.Book - amount}
	c.Book -= amount
	c.Accumulated += amount
	c.Elapsed++
	if c.Elapsed == c.Life {
		c.Status = "mature"
	}
	return "ok"
}

func (a *Asset) Undo(id, actor string, month int) string {
	if a == nil || a.Parts[id] == nil {
		return "missing"
	}
	c := a.Parts[id]
	if !c.inUse() {
		return "conflict"
	}
	entry, ok := c.Charges[month]
	if !ok {
		return "missing"
	}
	if a.Controller != actor {
		return "denied"
	}
	delete(c.Charges, month)
	c.Book = entry.Opening
	c.Accumulated -= entry.Charge
	c.Elapsed--
	c.Status = "service"
	return "ok"
}

func (c *Component) Schedule(month int) (map[int]int, string) {
	if c == nil {
		return nil, "missing"
	}
	if !c.inUse() {
		return nil, "conflict"
	}
	future := make(map[int]int)
	if _, posted := c.Charges[month]; posted {
		month++
	}
	for elapsed := c.Elapsed; elapsed < c.Life && month <= 1200; elapsed++ {
		future[month] = c.expense(elapsed)
		month++
	}
	return future, "ok"
}

type Statement struct{ Month, Gross, Expense, Loss, Carrying, Gain int }

func (s *Statement) include(c *Component) {
	if c.inUse() {
		s.Gross += c.Cost
		s.Carrying += c.Book
	}
	s.Expense += c.Charges[s.Month].Charge
	for _, v := range c.Assessments {
		if v.Month == s.Month {
			s.Loss += v.Loss
		}
	}
	if c.Sale != nil && c.Sale.Month == s.Month {
		s.Gain += c.Sale.Gain
	}
}

func (r *Register) Close(id string) string {
	if _, ok := r.Seals[id]; ok {
		return "duplicate"
	}
	report := Statement{Month: r.Month}
	incomplete := false
	for _, a := range r.Assets {
		if a.Status == "building" {
			continue
		}
		for _, c := range a.Parts {
			if c.pending() {
				return "pending"
			}
			if _, posted := c.Charges[r.Month]; c.Status == "service" && !posted {
				incomplete = true
			}
			report.include(c)
		}
	}
	if incomplete {
		return "incomplete"
	}
	if r.Month >= 1200 {
		return "limit"
	}
	r.Seals[id] = report
	r.Month++
	return "ok"
}
