package counting

import "network/decision"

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

func (rule Policy) Value(before, actual int) Variance {
	delta := actual - before
	pieces := magnitude(delta)
	// Cross multiplication preserves the boundary even for zero stock.
	within := pieces <= rule.Pieces && pieces*10000 <= before*rule.BasisPoints
	return Variance{actual, delta, delta * rule.UnitValue, within}
}

type Accuracy struct{ Applied, Exact, Short, Over int }

func (a *Accuracy) record(v Variance) {
	a.Applied++
	switch {
	case v.Delta < 0:
		a.Short -= v.Delta
	case v.Delta > 0:
		a.Over += v.Delta
	default:
		a.Exact++
	}
}

type Audit struct {
	Site                                                                   string
	Day, Applied, Obsolete, Abandoned, Within, Net, Absolute, Largest, Due int
}

// Disposition counts describe the instant of sealing. An obsolete sheet
// may later be abandoned without rewriting this statement.
func (p Program) Seal(id, site string, today int) decision.Code {
	if _, ok := p.Audits[id]; ok {
		return decision.Duplicate
	}
	a := Audit{Site: site, Day: today, Due: len(p.Due(site, today))}
	for _, s := range p.Sheets {
		if p.Lines[s.Line].Site != site {
			continue
		}
		switch s.Status {
		case "obsolete":
			a.Obsolete++
		case "abandoned":
			a.Abandoned++
		case "applied":
			a.Applied++
			if s.Within {
				a.Within++
			}
			a.Net += s.Value
			a.Absolute += magnitude(s.Value)
			a.Largest = max(a.Largest, -s.Value)
		}
	}
	p.Audits[id] = a
	return decision.OK
}
