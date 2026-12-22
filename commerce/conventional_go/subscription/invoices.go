package subscription

import "network/wire"

type invoice struct {
	Contract, Owner, DisputeStatus string
	Period                         cycle
	Charges                        price
	Due, Paid, Credit              int
	Exported                       bool
}

func (i *invoice) balance() int { return i.Charges.Total - i.Paid - i.Credit }

func (i *invoice) status() string {
	if i.balance() == 0 {
		return "settled"
	}
	if i.DisputeStatus == "pending" {
		return "disputed"
	}
	return "open"
}

func (s *state) bill(c wire.Command) wire.Result {
	if s.Invoices[c.ID] != nil {
		return result("duplicate")
	}
	sub := s.Contracts[c.Ref]
	if sub == nil {
		return result("missing")
	}
	if sub.Status != "active" {
		return result("conflict")
	}
	period := sub.Cycle
	if s.Today <= period.End {
		return result("early")
	}
	s.Invoices[c.ID] = &invoice{Contract: c.Ref, Owner: sub.Owner, Period: period,
		Charges: s.Plans[period.Plan].price(period.Units), Due: s.Today + 7}
	sub.LastInvoice = c.ID
	sub.Status = "paused"
	if sub.Stop {
		sub.Status = "ended"
	}
	return result("ok")
}

func (i *invoice) details(c wire.Command) wire.Result {
	p := i.Period
	fields := []any{i.Contract, p.Number, p.Start, p.End, p.Units, i.Charges.Total, i.Due}
	if c.Version != 1 {
		fields = append(fields, i.Paid, i.Credit, i.balance(), i.status())
	}
	return row(c.ID, fields...)
}

func (s *state) earned(i *invoice, c wire.Command) wire.Result {
	if c.Day < 1 || c.Day > s.Today {
		return result("invalid")
	}
	p := i.Period
	if c.Day < p.Start {
		return row(c.ID, 0, 0, 0, 0, 0)
	}
	if c.Day >= p.End {
		q := i.Charges
		return row(c.ID, q.Flat, q.Variable, q.Tax, i.Credit, q.Flat+q.Variable-i.Credit)
	}
	// Billed readings are immutable. Reprice cumulative usage so each
	// included unit and each marginal band applies once per period.
	units := 0
	for _, e := range s.Events {
		if e.Contract == i.Contract && e.Cycle == p.Number && e.Day <= c.Day {
			units += e.Adjusted
		}
	}
	flat := i.Charges.Flat * (c.Day - p.Start + 1) / (p.End - p.Start + 1)
	variable := s.Plans[p.Plan].price(units).Variable
	return row(c.ID, flat, variable, 0, 0, flat+variable)
}
