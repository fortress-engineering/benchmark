package count

import "network/application"

type Stock struct {
	Saleable, Reserved int
	Open               bool
}

type StockReader interface {
	Stock(site, sku string) (Stock, application.Status)
}

type Adjustment struct {
	Sheet, Site, SKU, Supervisor string
	Before, Reserved, After      int
}

// A duplicate sheet with the same terms must be acknowledged even if
// quantities changed after the first successful posting.
type StockWriter interface {
	Adjust(Adjustment) application.Status
}

func (o *Office) Post(id string, writer StockWriter) application.Status {
	s := o.Sheets[id]
	if s == nil {
		return application.Missing
	}
	if s.Status == "applied" {
		return application.OK
	}
	if s.Status != "approved" {
		return application.Conflict
	}
	l := o.Lines[s.Line]
	p := o.Rules[l.Policy]
	status := writer.Adjust(Adjustment{Sheet: id, Site: l.Site, SKU: p.SKU, Supervisor: s.Supervisor,
		Before: s.Before, Reserved: s.Reserved, After: s.Actual})
	switch status {
	case application.OK:
		s.Status, s.Posted = "applied", o.Today
		l.Open, l.Due = "", o.Today+p.Interval
		l.record(s.Delta)
	case "stale":
		// A definitive refusal leaves the sheet open for planner review.
		s.Status = "obsolete"
	default:
		return status
	}
	return application.OK
}
