package domain

type CountPolicy struct {
	SKU                                      string
	Pieces, UnitValue, Interval, BasisPoints int
}

func (p CountPolicy) Valid() bool {
	return p.Pieces >= 0 && p.Pieces <= 10000 && p.UnitValue >= 1 && p.UnitValue <= 100000 &&
		p.Interval >= 1 && p.Interval <= 365 && p.BasisPoints >= 0 && p.BasisPoints <= 10000
}

type CountVariance struct {
	Actual, Delta, Value int
	Within               bool
}

func (p CountPolicy) Compare(expected, actual int) CountVariance {
	delta := actual - expected
	difference := max(delta, -delta)
	within := difference <= p.Pieces && difference*10000 <= expected*p.BasisPoints
	return CountVariance{actual, delta, delta * p.UnitValue, within}
}

type CountLine struct {
	Site, Policy, SKU, Open              string
	NextDue, Applied, Exact, Short, Over int
}

func (l CountLine) Due(site string, today int) bool {
	return l.Site == site && l.Open == "" && l.NextDue <= today
}

func (l *CountLine) Apply(sheet *CountSheet, today, interval int) {
	sheet.Status, sheet.Posted = "applied", today
	l.Open, l.NextDue = "", today+interval
	l.Applied++
	switch {
	case sheet.Delta == 0:
		l.Exact++
	case sheet.Delta < 0:
		l.Short -= sheet.Delta
	default:
		l.Over += sheet.Delta
	}
}

type CountAudit struct {
	Site                                                                   string
	Day, Applied, Obsolete, Abandoned, Within, Net, Absolute, Largest, Due int
}

func (a *CountAudit) Include(s CountSheet) {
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
		a.Absolute += max(s.Value, -s.Value)
		a.Largest = max(a.Largest, -s.Value)
	}
}
