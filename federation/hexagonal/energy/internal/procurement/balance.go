package procurement

type Consumption struct {
	Unit, Facility            string
	First, Last               int
	Import, Export, Estimates int64
}

type Metering interface {
	Consumption(period string) (Consumption, string)
}

type Line struct {
	Round, Period, Status string
	Consumption
}

type Balance struct {
	Demand, Contracted, Buy, Sell, Charge, EstimatedSlots int64
}

func (s *Market) Allocate(meters Metering, id, round, period string) string {
	if s.Lines[id] != nil {
		return "duplicate"
	}
	r, err := s.round(round, "committed")
	if err != "" {
		return err
	}
	for _, l := range s.Lines {
		if l.Period == period && l.Status != "removed" {
			return "duplicate"
		}
	}
	c, err := meters.Consumption(period)
	if err != "" {
		return err
	}
	if c.Unit != r.Unit || c.First != r.First {
		return "mismatch"
	}
	for _, l := range s.Lines {
		if l.Round != round || l.Status != "attached" {
			continue
		}
		if l.Last != c.Last {
			return "mismatch"
		}
		if l.Facility == c.Facility {
			return "duplicate"
		}
	}
	s.Lines[id] = &Line{Round: round, Period: period, Status: "attached", Consumption: c}
	return ""
}

func (s *Market) Remove(id string) string {
	l := s.Lines[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "attached" || s.Rounds[l.Round].Status != "committed" {
		return "conflict"
	}
	l.Status = "removed"
	return ""
}

func (s *Market) Reconcile(id, actor string, buyPrice, sellPrice int64) string {
	r, err := s.round(id, "committed")
	if err != "" {
		return err
	}
	if actor != r.Auctioneer {
		return "denied"
	}
	if buyPrice < r.Price || buyPrice > 1000000 || sellPrice < 0 || sellPrice > r.Price {
		return "invalid"
	}
	b := Balance{Contracted: r.Volume}
	attached := false
	for _, l := range s.Lines {
		if l.Round == id && l.Status == "attached" {
			b.Demand += l.Import - l.Export
			b.EstimatedSlots += l.Estimates
			l.Status = "settled"
			attached = true
		}
	}
	if !attached {
		return "empty"
	}
	b.Buy = max(0, b.Demand-b.Contracted)
	b.Sell = max(0, b.Contracted-b.Demand)
	b.Charge = b.Contracted*r.Price + b.Buy*buyPrice - b.Sell*sellPrice
	r.Settlement = b
	r.Status = "balanced"
	if b.EstimatedSlots > 0 {
		r.Status = "provisional"
	}
	return ""
}

func (s *Market) Countersign(id, actor string) string {
	r, err := s.round(id, "provisional")
	if err != "" {
		return err
	}
	if actor == r.Auctioneer || actor == r.Buyer {
		return "separation"
	}
	r.Status = "balanced"
	return ""
}

func (s *Market) Balance(id string) (Balance, string) {
	r := s.Rounds[id]
	if r == nil {
		return Balance{}, "missing"
	}
	switch r.Status {
	case "provisional", "balanced", "closed":
		return r.Settlement, ""
	default:
		return Balance{}, "conflict"
	}
}
