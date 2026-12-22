package application

import "network/internal/domain"

func (s *Supply) slot(c Command) domain.Fault {
	if s.Slots[c.ID] != nil {
		return duplicate
	}
	if c.Day < s.Today || c.Units <= 0 {
		return domain.Invalid
	}
	for _, a := range s.Slots {
		if a.Site == c.Site && a.Day == c.Day {
			return duplicate
		}
	}
	s.Slots[c.ID] = &domain.Appointment{Site: c.Site, Day: c.Day, Capacity: c.Units, Remaining: c.Units}
	return ""
}

func (s *Supply) schedule(c SupplyCommand) domain.Fault {
	if s.Loads[c.ID] != nil {
		return duplicate
	}
	p := s.Purchases[c.Ref]
	if p == nil {
		return missing
	}
	if p.Status != "ordered" {
		return domain.Conflict
	}
	slot := s.Slots[c.Key]
	if slot == nil {
		return missing
	}
	load := &domain.Consignment{Purchase: c.Ref, Appointment: c.Key, Units: c.Units}
	if f := p.Schedule(load, slot, s.Today); f != "" {
		return f
	}
	s.Loads[c.ID] = load
	return ""
}

func (s *Supply) receive(c Command, inventory Inventory) domain.Fault {
	load := s.Loads[c.ID]
	if load == nil {
		return missing
	}
	p := s.Purchases[load.Purchase]
	switch c.Op {
	case "arrive":
		return load.Arrive(c.Actor, s.Today, *s.Slots[load.Appointment], *p)
	case "accept":
		return load.Accept(c.Actor)
	}
	if load.Status == "stocked" {
		return ""
	}
	if load.Status != "cleared" {
		return domain.Conflict
	}
	if f := inventory.Receive(c.ID, p.Site, p.SKU, load.Units); f != "" && f != duplicate {
		return f
	}
	load.Stock(p)
	return ""
}
