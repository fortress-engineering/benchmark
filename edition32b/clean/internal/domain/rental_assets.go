package domain

type AssetClass struct {
	SKU                           string
	Life, Cost, Interval, Salvage int
}

func (c AssetClass) Valid() bool {
	return c.Life >= 1 && c.Life <= 36500 && c.Cost >= 1 && c.Cost <= 1_000_000 &&
		c.Interval >= 1 && c.Interval <= 3650 && c.Salvage >= 0 && c.Salvage < c.Cost
}

type Asset struct {
	Class, Site, Custodian, Status              string
	Acquired, Commission, LastInspection, Meter int
	DisposalDay, Proceeds                       int
}

func (a *Asset) CommissionOn(today int) {
	a.Status, a.Commission, a.LastInspection = "available", today, today
}

func (a Asset) InspectedThrough(class AssetClass, day int) bool {
	return a.LastInspection+class.Interval >= day
}

func (a *Asset) Retire(actor string, busy bool, amount, today int) Fault {
	if a.Status != "available" && a.Status != "damaged" {
		return Conflict
	}
	if actor == a.Custodian {
		return Forbidden
	}
	if busy {
		return "busy"
	}
	if amount < 0 || amount > 1_000_000 {
		return Invalid
	}
	a.Status, a.DisposalDay, a.Proceeds = "disposed", today, amount
	return ""
}

type AssetValue struct {
	Cost, Accumulated, Disposal, Gain int
}

func (v AssetValue) Book() int { return v.Cost - v.Accumulated }

// Historical values before disposal exclude proceeds and gain.
// Round down once on the cumulative depreciation.
func (a Asset) Value(class AssetClass, day int) AssetValue {
	disposed := a.DisposalDay != 0 && a.DisposalDay <= day
	if disposed {
		day = a.DisposalDay
	}
	elapsed := min(day-a.Commission, class.Life)
	v := AssetValue{Cost: class.Cost, Accumulated: (class.Cost - class.Salvage) * elapsed / class.Life}
	if disposed {
		v.Disposal = a.Proceeds
		v.Gain = v.Disposal - v.Book()
	}
	return v
}

type CapitalSnapshot struct {
	Site                                         string
	Day, InService, Cost, Accumulated, TotalGain int
}

func (s *CapitalSnapshot) Include(a Asset, class AssetClass) {
	if a.Site != s.Site || a.Commission == 0 || a.Commission > s.Day {
		return
	}
	v := a.Value(class, s.Day)
	if a.DisposalDay != 0 && a.DisposalDay <= s.Day {
		s.TotalGain += v.Gain
		return
	}
	s.InService++
	s.Cost += v.Cost
	s.Accumulated += v.Accumulated
}
