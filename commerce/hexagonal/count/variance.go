package count

import "network/application"

type Variance struct {
	Actual, Delta, Value int
	Within               bool
}

func magnitude(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (p Policy) evaluate(before, actual int) Variance {
	delta := actual - before
	diff := magnitude(delta)
	return Variance{Actual: actual, Delta: delta, Value: delta * p.Value,
		Within: diff <= p.Tolerance && diff*10000 <= before*p.BasisPoints}
}

func (o *Office) Submit(id, actor string) application.Status {
	s := o.Sheets[id]
	if s == nil {
		return application.Missing
	}
	if s.Status != "counting" {
		return application.Conflict
	}
	if actor != s.Planner {
		return application.Forbidden
	}
	e := o.Exposure(s)
	if e.Bins == 0 {
		return "empty"
	}
	if e.Unfinished > 0 {
		return "pending"
	}
	if e.Units > 1000000 {
		return application.Invalid
	}
	if e.Units < s.Reserved {
		return application.Shortage
	}
	rule := o.Rules[o.Lines[s.Line].Policy]
	s.Variance = rule.evaluate(s.Before, e.Units)
	s.Status = "submitted"
	if !s.Within {
		s.Status = "exceptional"
	}
	return application.OK
}

type Classification struct{ Applied, Exact, Short, Over int }

func (c *Classification) record(delta int) {
	c.Applied++
	switch {
	case delta < 0:
		c.Short -= delta
	case delta > 0:
		c.Over += delta
	default:
		c.Exact++
	}
}
