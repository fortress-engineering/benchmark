package counting

import "network/decision"

type Warehouse interface {
	Observe(site, sku string) (Baseline, decision.Code)
	Adjust(Correction) decision.Code
}

type Correction struct {
	Sheet, Site, SKU, Supervisor string
	Baseline
	Actual int
}

// Only a definitive stale refusal permits abandoning a signed intent.
// An acknowledgment lost after adjustment leaves identical terms to retry.
func (p Program) Post(id string, today int, stock Warehouse) decision.Code {
	s := p.Sheets[id]
	if s == nil {
		return decision.Missing
	}
	if s.Status == "applied" {
		return decision.OK
	}
	if s.Status != "approved" {
		return decision.Conflict
	}
	l := p.Lines[s.Line]
	correction := Correction{id, l.Site, l.Policy.SKU, s.Supervisor, s.Baseline, s.Actual}
	switch d := stock.Adjust(correction); d {
	case "stale":
		s.Status = "obsolete"
	case decision.OK:
		s.Status, s.Posted = "applied", today
		l.Open, l.NextDue = "", today+l.Policy.Interval
		l.record(s.Variance)
	default:
		return d
	}
	return decision.OK
}
