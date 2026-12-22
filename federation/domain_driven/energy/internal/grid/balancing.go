package grid

// Consumption is a frozen value supplied by metering. Later settlement
// and reporting require no further interaction with the instrument.
type consumption struct {
	Unit, Facility                               string
	First, Last, Import, Export, Peak, Estimates int
}

type line struct {
	Period, Status string
	Usage          consumption
}

type balance struct {
	Demand, Buy, Sell, Charge, EstimatedSlots int
}

func (r *round) attach(id, period string, usage consumption) string {
	if usage.Unit != r.Unit || usage.First != r.First {
		return "mismatch"
	}
	for _, l := range r.Lines {
		if l.Status != "attached" {
			continue
		}
		if l.Usage.Last != usage.Last {
			return "mismatch"
		}
		if l.Usage.Facility == usage.Facility {
			return "duplicate"
		}
	}
	r.Lines[id] = &line{Period: period, Status: "attached", Usage: usage}
	return "ok"
}

func (r *round) remove(id string) string {
	l := r.Lines[id]
	if l.Status != "attached" || r.Status != "committed" {
		return "conflict"
	}
	l.Status = "removed"
	return "ok"
}

func (r *round) reconcile(actor string, buyPrice, sellPrice int) string {
	if r.Status != "committed" {
		return "conflict"
	}
	if r.Auctioneer != actor {
		return "denied"
	}
	if buyPrice < r.Price || buyPrice > 1_000_000 || sellPrice < 0 || sellPrice > r.Price {
		return "invalid"
	}
	var b balance
	attached := false
	for _, l := range r.Lines {
		if l.Status != "attached" {
			continue
		}
		attached = true
		b.Demand += l.Usage.Import - l.Usage.Export
		b.EstimatedSlots += l.Usage.Estimates
		l.Status = "settled"
	}
	if !attached {
		return "empty"
	}
	b.Buy = max(b.Demand-r.Volume, 0)
	b.Sell = max(r.Volume-b.Demand, 0)
	b.Charge = r.Volume*r.Price + b.Buy*buyPrice - b.Sell*sellPrice
	r.Balance = b
	r.Status = "balanced"
	if b.EstimatedSlots > 0 {
		r.Status = "provisional"
	}
	return "ok"
}

func (r *round) countersign(actor string) string {
	if r.Status != "provisional" {
		return "conflict"
	}
	if actor == r.Auctioneer || actor == r.Buyer {
		return "separation"
	}
	r.Status = "balanced"
	return "ok"
}
