package shop

import (
	"orders/internal/forms"
	"orders/internal/tables"
)

func (s *Store) packed(id string) int {
	n := 0
	for _, p := range s.Parcels {
		if p.ID == id {
			n += p.Units
		}
	}
	return n
}
func (s *Store) manifest(c Command) string {
	o, ok := s.Orders[c.ID]
	if !ok {
		return "unknown_order"
	}
	if o.Status != "paid" {
		return "conflict"
	}
	if c.Op == "route" {
		if s.packed(c.ID) != 0 {
			return "conflict"
		}
		labels := tables.Directory{}
		name := labels.Country(c.Locale, c.Country)
		area := labels.Region(c.Country, c.Book, c.Region)
		if name == "" || area == "" {
			return "destination"
		}
		if s.Routes == nil {
			s.Routes = make(map[string]forms.Address)
		}
		s.Routes[c.ID] = forms.Address{Country: c.Country, Region: c.Region, Label: name, Area: area}
		return "ok"
	}
	if _, ok := s.Routes[c.ID]; !ok {
		return "unrouted"
	}
	if c.Parcel == "" {
		return "invalid"
	}
	p, used := s.Parcels[c.Parcel]
	if c.Op == "unpack" {
		if !used || p.ID != c.ID {
			return "unknown_parcel"
		}
		delete(s.Parcels, c.Parcel)
	} else {
		if used {
			return "duplicate"
		}
		if c.Units <= 0 || c.Units > o.Units-s.packed(c.ID) {
			return "capacity"
		}
		if s.Parcels == nil {
			s.Parcels = map[string]forms.Parcel{}
		}
		s.Parcels[c.Parcel] = forms.Parcel{ID: c.ID, Units: c.Units}
	}
	return "ok"
}
