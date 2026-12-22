package assurance

import "network/wire"

type grant struct {
	Notice           string
	Amount           int
	Status, Approver string
	Period           int
}

func (s *state) relief(c wire.Command) wire.Result {
	if s.Grants[c.ID] != nil {
		return result("duplicate")
	}
	n := s.Notices[c.Ref]
	if n == nil {
		return result("missing")
	}
	i := s.Incidents[s.Alerts[n.Alert].Incident]
	if n.Status != "remedied" || i.Status != "active" {
		return result("conflict")
	}
	if i.Severity == "advisory" {
		return result("excluded")
	}
	if n.Grant != "" {
		return result("duplicate")
	}
	if c.Actor != i.Coordinator {
		return result("forbidden")
	}
	if c.Amount < 1 || c.Amount > i.Cap {
		return result("invalid")
	}
	n.Grant = c.ID
	s.Grants[c.ID] = &grant{Notice: c.Ref, Amount: c.Amount, Status: "proposed"}
	return result("ok")
}

func (s *state) payment(c wire.Command, call wire.Call) wire.Result {
	g := s.Grants[c.ID]
	if g == nil {
		return result("missing")
	}
	switch c.Op {
	case "grant":
		return row(c.ID, g.Notice, g.Amount, g.Status, g.Approver, g.Period)
	case "approve":
		if g.Status != "proposed" {
			return result("conflict")
		}
		n := s.Notices[g.Notice]
		i := s.Incidents[s.Alerts[n.Alert].Incident]
		if !i.independent(c.Actor) || c.Actor == n.Owner {
			return result("forbidden")
		}
		g.Status, g.Approver = "approved", c.Actor
	case "issue":
		if g.Status == "issued" || g.Status == "paid" {
			return result("ok")
		}
		if g.Status != "approved" {
			return result("conflict")
		}
		r := contact(call, "merchant", wire.Command{Op: "payout", ID: "Q~" + c.ID, Amount: g.Amount, Actor: g.Approver})
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
		g.Status = "issued"
	case "settle":
		if g.Status == "paid" {
			return result("ok")
		}
		if g.Status != "issued" {
			return result("conflict")
		}
		p, code := read(call, "merchant", "payment", "Q~"+c.ID, 9)
		if code != "ok" {
			return result(code)
		}
		if p[4] != "settled" {
			return result("waiting")
		}
		if p[0] != "payout" || number(p[2]) != g.Amount || p[5] != g.Approver {
			return result("disputed")
		}
		g.Status, g.Period = "paid", number(p[7])
	}
	return result("ok")
}
