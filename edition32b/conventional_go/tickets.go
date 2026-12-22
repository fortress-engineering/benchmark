package main

import "network/wire"

type ticket struct {
	Device, Owner, Site, Recall, Status string
	Opened, ClosedDay                   int
	Covered                             bool
	Diagnosis, Technician, Visit        string
	Labor                               int
	Parts                               []string
	Agreed                              *repairQuote
	Paid                                int
	Claim                               string
}

func (s *serviceState) openTicket(c wire.Command, call wire.Call) wire.Result {
	if s.Tickets[c.ID] != nil {
		return result("duplicate")
	}
	d := s.Devices[c.Ref]
	if d == nil {
		return result("missing")
	}
	if d.Status != "active" {
		return result("conflict")
	}
	if d.Owner != c.Actor {
		return result("forbidden")
	}
	if d.OpenTicket != "" {
		return result("busy")
	}
	p := s.Policies[d.Policy]
	if c.Key != "" {
		if code := s.checkRecall(c.Key, c.Ref, p.SKU, c.Site); code != "ok" {
			return result(code)
		}
	}
	slots, code := s.availableSlots(d.Order, p.SKU, call)
	if code != "ok" {
		return result(code)
	}
	if slots < 0 {
		return result("review")
	}
	s.Tickets[c.ID] = &ticket{
		Device: c.Ref, Owner: d.Owner, Site: c.Site, Recall: c.Key, Opened: s.Today, Status: "open",
		Covered: c.Key != "" || (s.Today <= d.Expiry && d.Claims < p.MaxClaims),
	}
	d.OpenTicket = c.ID
	return result("ok")
}

func (t *ticket) details(id string, version int) wire.Result {
	covered := 0
	if t.Covered {
		covered = 1
	}
	fields := []any{t.Device, t.Owner, t.Site, t.Opened, t.Recall, covered, t.Status}
	if version != 1 {
		fields = append(fields, t.Technician, t.Visit, t.ClosedDay)
	}
	return row(id, fields...)
}

func (s *serviceState) intake(c wire.Command) wire.Result {
	t := s.Tickets[c.ID]
	if t == nil {
		return result("missing")
	}
	switch c.Op {
	case "case":
		return t.details(c.ID, c.Version)
	case "diagnose":
		if t.Status != "open" {
			return result("conflict")
		}
		if c.Actor == t.Owner {
			return result("forbidden")
		}
		if c.Kind != "wear" && c.Kind != "damage" && c.Kind != "failure" {
			return result("invalid")
		}
		if c.Amount <= 0 || c.Amount > 1_000_000 {
			return result("invalid")
		}
		if c.Kind == "damage" && t.Recall == "" {
			t.Covered = false
		}
		t.Status, t.Technician, t.Diagnosis, t.Labor = "estimated", c.Actor, c.Kind, c.Amount
	case "cancel":
		if t.Status != "open" && t.Status != "estimated" {
			return result("conflict")
		}
		if c.Actor != t.Owner {
			return result("forbidden")
		}
		t.Status = "cancelled"
		s.Devices[t.Device].OpenTicket = ""
	case "estimate":
		if t.Status == "open" || t.Status == "cancelled" {
			return result("conflict")
		}
		q := s.estimate(t)
		return row(c.ID, q.Total, q.Benefit, q.due())
	case "consent":
		if t.Status != "estimated" {
			return result("conflict")
		}
		if t.Owner != c.Actor {
			return result("forbidden")
		}
		q := s.estimate(t)
		if c.Amount != q.due() {
			return result("mismatch")
		}
		t.Agreed = &q
		t.Status = "accepted"
	}
	return result("ok")
}

type repairQuote struct {
	Total, Benefit int
}

func (q repairQuote) due() int { return q.Total - q.Benefit }

// Only a live estimate consults the current balance of device benefits.
func (s *serviceState) estimate(t *ticket) repairQuote {
	if t.Agreed != nil {
		return *t.Agreed
	}
	q := repairQuote{Total: t.Labor}
	for _, id := range t.Parts {
		p := s.Parts[id]
		if p.Status != "withdrawn" {
			q.Total += p.Units * p.Price
		}
	}
	if t.Recall != "" {
		q.Benefit = q.Total
	} else if t.Covered {
		d := s.Devices[t.Device]
		deductible := s.Policies[d.Policy].Deductible
		q.Benefit = min(d.Remaining, max(0, q.Total-deductible))
	}
	return q
}
