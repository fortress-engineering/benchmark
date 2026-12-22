package energy

import "network/wire"

type line struct {
	Round, Period, Facility, Status string
	Last, Import, Export, Estimates int64
}

type settlement struct {
	Demand, Buy, Sell, Charge, Estimates int64
}

func (s *market) allocate(c wire.Command, call wire.Call) wire.Result {
	if s.Lines[c.ID] != nil {
		return result("duplicate")
	}
	r := s.Rounds[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "committed" {
		return result("conflict")
	}
	for _, l := range s.Lines {
		if l.Period == c.Key && l.Status != "removed" {
			return result("duplicate")
		}
	}
	period, reply := projection(call, "metering", "consumption", c.Key, 8)
	if reply.Code != "ok" {
		return reply
	}
	if period[0] != r.Unit || number(period[2]) != int64(r.First) {
		return result("mismatch")
	}
	last := number(period[3])
	for _, l := range s.Lines {
		if l.Round != c.Ref || l.Status != "attached" {
			continue
		}
		if l.Last != last {
			return result("mismatch")
		}
		if l.Facility == period[1] {
			return result("duplicate")
		}
	}
	s.Lines[c.ID] = &line{
		Round: c.Ref, Period: c.Key, Facility: period[1], Last: last,
		Import: number(period[4]), Export: number(period[5]),
		Estimates: number(period[7]), Status: "attached",
	}
	return result("ok")
}

func (s *market) consumption(c wire.Command) wire.Result {
	l := s.Lines[c.ID]
	if l == nil {
		return result("missing")
	}
	if c.Op == "line" {
		return row(c.ID, "%s:%s:%s:%d:%d:%d:%d:%s", l.Round, l.Period, l.Facility, l.Last, l.Import, l.Export, l.Estimates, l.Status)
	}
	if l.Status != "attached" || s.Rounds[l.Round].Status != "committed" {
		return result("conflict")
	}
	l.Status = "removed"
	return result("ok")
}

func (s *market) balancing(c wire.Command) wire.Result {
	r := s.Rounds[c.ID]
	if r == nil {
		return result("missing")
	}
	switch c.Op {
	case "reconcile":
		if r.Status != "committed" {
			return result("conflict")
		}
		if c.Actor != r.Auctioneer {
			return result("denied")
		}
		buy, sell := int64(c.Amount), int64(c.Tax)
		if buy < r.Price || buy > 1_000_000 || sell < 0 || sell > r.Price {
			return result("invalid")
		}
		return s.reconcile(c.ID, r, buy, sell)
	case "countersign":
		if r.Status != "provisional" {
			return result("conflict")
		}
		if c.Actor == r.Auctioneer || c.Actor == r.Buyer {
			return result("separation")
		}
		r.Status = "balanced"
		return result("ok")
	default: // balance
		if r.Status != "provisional" && r.Status != "balanced" && r.Status != "closed" {
			return result("conflict")
		}
		b := r.Balance
		return row(c.ID, "%d:%d:%d:%d:%d:%d", b.Demand, r.Volume, b.Buy, b.Sell, b.Charge, b.Estimates)
	}
}

func (s *market) reconcile(id string, r *round, buyPrice, sellPrice int64) wire.Result {
	var b settlement
	found := false
	for _, l := range s.Lines {
		if l.Round != id || l.Status != "attached" {
			continue
		}
		found = true
		b.Demand += l.Import - l.Export
		b.Estimates += l.Estimates
		l.Status = "settled"
	}
	if !found {
		return result("empty")
	}
	b.Buy = max(0, b.Demand-r.Volume)
	b.Sell = max(0, r.Volume-b.Demand)
	b.Charge = r.Volume*r.Price + b.Buy*buyPrice - b.Sell*sellPrice
	r.Balance = b
	r.Status = "balanced"
	if b.Estimates > 0 {
		r.Status = "provisional"
	}
	return result("ok")
}
