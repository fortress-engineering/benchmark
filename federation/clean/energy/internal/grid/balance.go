package grid

import "network/group/energy/internal/market"

func (s Service) Allocate(id, round, period string) string {
	if s.Store.Lines[id] != nil {
		return "duplicate"
	}
	r, code := s.round(round, "committed")
	if code != "" {
		return code
	}
	for _, l := range s.Store.Lines {
		if l.Period == period && l.Status != "removed" {
			return "duplicate"
		}
	}
	p, code := s.Metering.Consumption(period)
	if code != "" {
		return code
	}
	if r.Unit != p.Unit || r.First != p.First {
		return "mismatch"
	}
	lines := s.Store.Attached(round)
	if len(lines) > 0 && lines[0].Last != p.Last {
		return "mismatch"
	}
	for _, l := range lines {
		if l.Facility == p.Facility {
			return "duplicate"
		}
	}
	s.Store.Lines[id] = &market.Line{Round: round, Period: period, Status: "attached", Consumption: p}
	return ""
}

func (s Service) Remove(id string) string {
	l := s.Store.Lines[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "attached" || s.Store.Rounds[l.Round].Status != "committed" {
		return "conflict"
	}
	l.Status = "removed"
	return ""
}

func (s Service) Reconcile(id, actor string, buy, sell int) string {
	r, code := s.round(id, "committed")
	if code != "" {
		return code
	}
	if actor != r.Auctioneer {
		return "denied"
	}
	if buy < r.Price || buy > 1000000 || sell < 0 || sell > r.Price {
		return "invalid"
	}
	lines := s.Store.Attached(id)
	if len(lines) == 0 {
		return "empty"
	}
	r.Reconcile(lines, buy, sell)
	return ""
}

func (s Service) Countersign(id, actor string) string {
	r, code := s.round(id, "provisional")
	if code != "" {
		return code
	}
	if actor == r.Auctioneer || actor == r.Buyer {
		return "separation"
	}
	r.Status = "balanced"
	return ""
}

func (s Service) Balance(id string) (market.Balance, string) {
	r := s.Store.Rounds[id]
	if r == nil {
		return market.Balance{}, "missing"
	}
	if r.Status != "provisional" && r.Status != "balanced" && r.Status != "closed" {
		return market.Balance{}, "conflict"
	}
	return r.Balance, ""
}
