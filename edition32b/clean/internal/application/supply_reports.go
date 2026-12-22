package application

import "network/internal/domain"

type Partner struct {
	domain.Supplier
	Arrears int
}

func (s *Supply) aging() map[string]domain.Aging {
	totals := make(map[string]domain.Aging)
	for _, bill := range s.Bills {
		load := s.Loads[bill.Consignment]
		vendor := s.Purchases[load.Purchase].Vendor
		balance := totals[vendor]
		balance.Include(*bill, load.Gross, s.Today)
		totals[vendor] = balance
	}
	return totals
}

func (s *Supply) quality(id string) domain.Quality {
	var q domain.Quality
	for _, p := range s.Purchases {
		if p.Vendor == id && p.Status != "terminated" {
			q.Outstanding += p.Units - p.Received
		}
	}
	for _, load := range s.Loads {
		if s.Purchases[load.Purchase].Vendor == id {
			q.Include(*load)
		}
	}
	return q
}

func (s *Supply) querySupply(c Command) Result {
	id := c.ID
	switch c.Op {
	case "partner", "quality", "aging":
		v := s.Vendors[id]
		if v == nil {
			return outcome(missing)
		}
		if c.Op == "quality" {
			return Result{Key: id, View: s.quality(id)}
		}
		a := s.aging()[id]
		if c.Op == "aging" {
			return read(id, &a)
		}
		return read(id, &Partner{Supplier: *v, Arrears: a.Arrears()})
	case "rank":
		best, f := s.rank(id)
		if f != "" {
			return outcome(f)
		}
		return read(id, best)
	case "agreement":
		return read(id, s.Agreements[id])
	case "forecast":
		return read(id, s.Plans[id])
	case "tender":
		return read(id, s.Tenders[id])
	case "purchase":
		return read(id, s.Purchases[id])
	case "window":
		return read(id, s.Slots[id])
	case "inbound":
		return read(id, s.Loads[id])
	case "bill":
		return read(id, s.Bills[id])
	default:
		return outcome(unknown)
	}
}
