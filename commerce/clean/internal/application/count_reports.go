package application

import "network/internal/domain"

type DueLine struct {
	SKU                 string
	Due, Late, Priority int
}
type DueLines map[string]DueLine

func (o *CountingOffice) seal(id, site string) domain.Fault {
	if o.Audits[id] != nil {
		return duplicate
	}
	audit := &domain.CountAudit{Site: site, Day: o.Today}
	for _, s := range o.Sheets {
		if o.Lines[s.Line].Site == site {
			audit.Include(*s)
		}
	}
	for _, line := range o.Lines {
		if line.Due(site, o.Today) {
			audit.Due++
		}
	}
	o.Audits[id] = audit
	return ""
}

func (o *CountingOffice) report(c Command) Result {
	switch c.Op {
	case "due":
		due := make(DueLines)
		for id, l := range o.Lines {
			if l.Due(c.Site, o.Today) {
				late := o.Today - l.NextDue
				due[id] = DueLine{l.SKU, l.NextDue, late, (late + 1) * o.Policies[l.Policy].UnitValue}
			}
		}
		return Result{View: due}
	case "tally":
		s := o.Sheets[o.BinSheet[c.ID]]
		if s == nil {
			return outcome(missing)
		}
		return read(c.ID, s.Bins[c.ID])
	case "exposure":
		s := o.Sheets[c.ID]
		if s == nil {
			return outcome(missing)
		}
		return Result{Key: c.ID, View: s.Exposure()}
	case "sheet":
		return read(c.ID, o.Sheets[c.ID])
	case "classify":
		return read(c.ID, o.Lines[c.ID])
	case "report":
		return read(c.ID, o.Audits[c.ID])
	}
	return outcome(unknown)
}
