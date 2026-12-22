package main

import "network/wire"

type repairPayment struct {
	Ticket, Collector string
	Amount            int
}

func (t *ticket) balance() int { return t.Agreed.due() - t.Paid }

func (s *serviceState) collectPayment(c wire.Command) wire.Result {
	if _, ok := s.Payments[c.ID]; ok {
		return result("duplicate")
	}
	t := s.Tickets[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "repaired" {
		return result("conflict")
	}
	if c.Actor == t.Owner || c.Actor == s.Shifts[t.Visit].Technician {
		return result("forbidden")
	}
	if c.Amount <= 0 || c.Amount > t.balance() {
		return result("invalid")
	}
	t.Paid += c.Amount
	s.Payments[c.ID] = repairPayment{Ticket: c.Ref, Collector: c.Actor, Amount: c.Amount}
	return result("ok")
}

func (s *serviceState) delivery(c wire.Command, call wire.Call) wire.Result {
	t := s.Tickets[c.ID]
	if t == nil {
		return result("missing")
	}
	if t.Status == "closed" {
		return result("ok")
	}
	if c.Op == "release" {
		if t.Status == "outbound" {
			return result("ok")
		}
		if t.Status != "repaired" {
			return result("conflict")
		}
		if t.balance() != 0 {
			return result("balance")
		}
		r := contact(call, "carrier", wire.Command{Op: "book", ID: "R~" + c.ID, Ref: t.Device, Site: t.Site, Units: 1})
		if r.Code != "ok" {
			return r
		}
		t.Status = "outbound"
	} else {
		if t.Status != "outbound" {
			return result("conflict")
		}
		r := contact(call, "carrier", wire.Command{Op: "track", ID: "R~" + c.ID})
		if r.Code != "ok" {
			return r
		}
		t.Status, t.ClosedDay = "closed", s.Today
		s.Devices[t.Device].OpenTicket = ""
	}
	return result("ok")
}

// Only final decisions affect the invoice and site totals. A challenged
// assessment leaves the entire original benefit outstanding.
func (s *serviceState) settlement(t *ticket) (recovered, writtenOff int) {
	claim := s.Claims[t.Claim]
	if claim == nil || claim.Status != "settled" {
		return 0, 0
	}
	return claim.Approved, t.Agreed.Benefit - claim.Approved
}

func (s *serviceState) invoice(id string) wire.Result {
	t := s.Tickets[id]
	if t == nil {
		return result("missing")
	}
	if t.Agreed == nil {
		return result("conflict")
	}
	paid, loss := s.settlement(t)
	return row(id, t.Agreed.Total, t.Agreed.Benefit, t.Paid, t.balance(), paid, loss)
}

type serviceReport struct {
	Site                                            string
	Day, Count, Charges, Benefit, Paid, Outstanding int
	Unsettled, Recovered, WrittenOff                int
}

func (s *serviceState) snapshot(c wire.Command) wire.Result {
	if _, ok := s.Reports[c.ID]; ok {
		return result("duplicate")
	}
	r := serviceReport{Site: c.Site, Day: s.Today}
	for _, t := range s.Tickets {
		if t.Site != c.Site || t.Agreed == nil {
			continue
		}
		r.Count++
		r.Charges += t.Agreed.Total
		r.Benefit += t.Agreed.Benefit
		r.Paid += t.Paid
		r.Outstanding += t.balance()
		recovered, loss := s.settlement(t)
		r.Recovered += recovered
		r.WrittenOff += loss
	}
	r.Unsettled = r.Benefit - r.Recovered - r.WrittenOff
	s.Reports[c.ID] = r
	return result("ok")
}

func (r serviceReport) details(id string, version int) wire.Result {
	fields := []any{r.Day, r.Count, r.Charges, r.Benefit, r.Paid, r.Outstanding}
	if version != 1 {
		fields = append(fields, r.Unsettled, r.Recovered, r.WrittenOff)
	}
	return row(id, fields...)
}
