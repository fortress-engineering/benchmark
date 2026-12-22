package main

import "network/wire"

type vendor struct {
	Kind, Status          string
	Limit, Days, Exposure int
}

func validCredit(limit, days int) bool {
	return limit > 0 && days >= 1 && days <= 120
}

func (s *supplyState) addVendor(c wire.Command) wire.Result {
	if s.Vendors[c.ID] != nil {
		return result("duplicate")
	}
	if !validCredit(c.Amount, c.Day) || (c.Kind != "domestic" && c.Kind != "import") {
		return result("invalid")
	}
	s.Vendors[c.ID] = &vendor{Kind: c.Kind, Status: "active", Limit: c.Amount, Days: c.Day}
	return result("ok")
}

func (s *supplyState) handleVendor(c wire.Command) wire.Result {
	v := s.Vendors[c.ID]
	if v == nil {
		return result("missing")
	}
	switch c.Op {
	case "suspend":
		if v.Status != "active" {
			return result("conflict")
		}
		v.Status = "suspended"
	case "reinstate":
		if v.Status != "suspended" {
			return result("conflict")
		}
		v.Status = "active"
	case "revise":
		if !validCredit(c.Amount, c.Day) {
			return result("invalid")
		}
		if c.Amount < v.Exposure {
			return result("exposure")
		}
		v.Limit, v.Days = c.Amount, c.Day
	case "partner":
		return row(c.ID, v.Kind, v.Status, v.Limit, v.Days, v.Exposure, s.aging()[c.ID].arrears())
	case "aging":
		a := s.aging()[c.ID]
		return row(c.ID, a.current, a.days1to30, a.days31to60, a.older, a.disputed)
	case "quality":
		return s.quality(c.ID)
	}
	return result("ok")
}

type agreement struct {
	Vendor, SKU, Status      string
	Price, Lot, Rate, Expiry int
}

func (a *agreement) validOn(day int) bool {
	return a.Status == "active" && day <= a.Expiry
}

func (s *supplyState) addAgreement(c wire.Command) wire.Result {
	if s.Agreements[c.ID] != nil {
		return result("duplicate")
	}
	v := s.Vendors[c.Ref]
	if v == nil {
		return result("missing")
	}
	if v.Status != "active" {
		return result("suspended")
	}
	if c.Amount < 1 || c.Amount > 100000 || c.Units <= 0 || c.Tax < 0 || c.Tax > 5000 || c.Day < s.Today {
		return result("invalid")
	}
	s.Agreements[c.ID] = &agreement{
		Vendor: c.Ref, SKU: c.SKU, Status: "active",
		Price: c.Amount, Lot: c.Units, Rate: c.Tax, Expiry: c.Day,
	}
	return result("ok")
}

func (s *supplyState) handleAgreement(c wire.Command) wire.Result {
	a := s.Agreements[c.ID]
	if a == nil {
		return result("missing")
	}
	if c.Op == "agreement" {
		return row(c.ID, a.Vendor, a.SKU, a.Price, a.Lot, a.Rate, a.Expiry, a.Status)
	}
	if a.Status != "active" {
		return result("conflict")
	}
	a.Status = "rescinded"
	return result("ok")
}
