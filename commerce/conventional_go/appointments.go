package main

import "network/wire"

type appointment struct {
	Site                     string
	Day, Capacity, Remaining int
}

func (s *supplyState) addSlot(c wire.Command) wire.Result {
	if s.Slots[c.ID] != nil {
		return result("duplicate")
	}
	if c.Day < s.Today || c.Units <= 0 {
		return result("invalid")
	}
	for _, slot := range s.Slots {
		if slot.Site == c.Site && slot.Day == c.Day {
			return result("duplicate")
		}
	}
	s.Slots[c.ID] = &appointment{Site: c.Site, Day: c.Day, Capacity: c.Units, Remaining: c.Units}
	return result("ok")
}

// Only the remainder needs multiplication before division. The product
// is bounded by the square of the total units, independent of award value.
func (p *purchase) cumulativeTax(units int) int {
	return (p.Tax/p.Units)*units + (p.Tax%p.Units)*units/p.Units
}

func (s *supplyState) bookConsignment(c wire.Command) wire.Result {
	if s.Consignments[c.ID] != nil {
		return result("duplicate")
	}
	p := s.Purchases[c.Ref]
	if p == nil {
		return result("missing")
	}
	if p.Status != "ordered" {
		return result("conflict")
	}
	slot := s.Slots[c.Key]
	if slot == nil {
		return result("missing")
	}
	if slot.Site != p.Site {
		return result("mismatch")
	}
	if slot.Day < s.Today {
		return result("late")
	}
	if c.Units <= 0 {
		return result("invalid")
	}
	if c.Units > p.Units-p.Planned {
		return result("shortage")
	}
	if c.Units > slot.Remaining {
		return result("capacity")
	}
	tax := p.cumulativeTax(p.Planned+c.Units) - p.cumulativeTax(p.Planned)
	s.Consignments[c.ID] = &consignment{
		Purchase: c.Ref, Appointment: c.Key, Units: c.Units,
		Gross: p.Price*c.Units + tax, Tax: tax, Status: "scheduled",
	}
	p.Planned += c.Units
	slot.Remaining -= c.Units
	return result("ok")
}
