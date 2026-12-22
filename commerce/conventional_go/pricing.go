package main

import "network/wire"

type tariff struct {
	SKU, Currency          string
	Price, Minimum, Expiry int
	Active                 bool
}

type deal struct {
	Buyer, SKU                      string
	Price, Units, Available, Expiry int
}

func validQuantity(units int) bool {
	return units > 0 && units <= 10000
}

func validPrice(price int) bool {
	return price > 0 && price <= 100000
}

func (s *salesState) handleTariff(c wire.Command) wire.Result {
	t := s.Tariffs[c.ID]
	if c.Op == "retire" {
		if t == nil {
			return result("missing")
		}
		if !t.Active {
			return result("conflict")
		}
		t.Active = false
		return result("ok")
	}
	if t != nil {
		return result("duplicate")
	}
	if !validPrice(c.Amount) || !validQuantity(c.Units) || c.Day < s.Today {
		return result("invalid")
	}
	s.Tariffs[c.ID] = &tariff{SKU: c.SKU, Currency: c.Kind, Price: c.Amount, Minimum: c.Units, Expiry: c.Day, Active: true}
	return result("ok")
}

func (s *salesState) handleDeal(c wire.Command) wire.Result {
	d := s.Deals[c.ID]
	if c.Op == "quota" {
		if d == nil {
			return result("missing")
		}
		return row(c.ID, d.Buyer, d.SKU, d.Price, d.Units, d.Available, d.Expiry)
	}
	if d != nil {
		return result("duplicate")
	}
	b := s.Buyers[c.Ref]
	if b == nil {
		return result("missing")
	}
	if b.Status != "active" {
		return result("blocked")
	}
	if !validPrice(c.Amount) || !validQuantity(c.Units) || c.Day < s.Today {
		return result("invalid")
	}
	s.Deals[c.ID] = &deal{Buyer: c.Ref, SKU: c.SKU, Price: c.Amount, Units: c.Units, Available: c.Units, Expiry: c.Day}
	return result("ok")
}

// A deal may improve an eligible tariff, never supply a missing one.
// Ties between equally priced deals use their own IDs.
func (s *salesState) price(o *offer, currency string) bool {
	price := 0
	for id, t := range s.Tariffs {
		if !t.Active || t.Currency != currency || t.SKU != o.SKU || t.Minimum > o.Units || t.Expiry < o.Expiry {
			continue
		}
		if o.Tariff == "" || t.Price < price || (t.Price == price && id < o.Tariff) {
			o.Tariff, price = id, t.Price
		}
	}
	if o.Tariff == "" {
		return false
	}
	for id, d := range s.Deals {
		if d.Buyer != o.Buyer || d.SKU != o.SKU || d.Available < o.Units || d.Expiry < o.Expiry {
			continue
		}
		if d.Price < price || (d.Price == price && o.Deal != "" && id < o.Deal) {
			o.Deal, price = id, d.Price
		}
	}
	o.List = price * o.Units
	return true
}
