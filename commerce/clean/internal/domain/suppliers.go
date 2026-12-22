package domain

type Supplier struct {
	Kind, Status          string
	Limit, Days, Exposure int
}

func NewSupplier(kind string, limit, days int) (*Supplier, Fault) {
	if kind != "import" && kind != "domestic" {
		return nil, Invalid
	}
	s := &Supplier{Kind: kind, Status: "active"}
	if f := s.Revise(limit, days); f != "" {
		return nil, f
	}
	return s, ""
}

func (s *Supplier) Revise(limit, days int) Fault {
	if limit <= 0 || days < 1 || days > 120 {
		return Invalid
	}
	if limit < s.Exposure {
		return "exposure"
	}
	s.Limit, s.Days = limit, days
	return ""
}

func (s *Supplier) SetSuspended(suspend bool) Fault {
	if suspend == (s.Status == "suspended") {
		return Conflict
	}
	if suspend {
		s.Status = "suspended"
	} else {
		s.Status = "active"
	}
	return ""
}

func (s Supplier) CanCommit(gross, arrears int) bool {
	return s.Status == "active" && arrears == 0 && gross <= s.Limit-s.Exposure
}

type Agreement struct {
	Supplier, SKU, Status    string
	Price, Lot, Rate, Expiry int
}

func (s Supplier) Offer(a *Agreement, today int) Fault {
	if s.Status != "active" {
		return "suspended"
	}
	if a.Price < 1 || a.Price > 100000 || a.Lot <= 0 || a.Rate < 0 || a.Rate > 5000 || a.Expiry < today {
		return Invalid
	}
	a.Status = "active"
	return ""
}

func (a Agreement) Current(today int) bool {
	return a.Status == "active" && today <= a.Expiry
}

func (a *Agreement) Rescind() Fault {
	if a.Status != "active" {
		return Conflict
	}
	a.Status = "rescinded"
	return ""
}
