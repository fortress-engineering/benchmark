package core

import "orders/internal/forms"

// Shipping supplies reference lookups and indivisible manifest changes.
type Shipping interface {
	Destination(country, locale, book, region string) (forms.Address, bool)
	Route(id string, to forms.Address)
	Record(parcel string, p forms.Parcel)
	Remove(parcel string)
}

func remaining(d State, id string, n int) int {
	for _, p := range d.Parcels {
		if p.ID == id {
			n -= p.Units
		}
	}
	return n
}
func ready(d State, id string, n int) bool {
	_, managed := d.Routes[id]
	return !managed || remaining(d, id, n) == 0
}
func (s service) allocate(c Command, d State) string {
	o, found := d.Orders[c.ID]
	if !found {
		return "unknown_order"
	}
	if o.Status != "paid" {
		return "conflict"
	}
	free := remaining(d, c.ID, o.Units)
	if c.Op == "route" {
		if free != o.Units {
			return "conflict"
		}
		dest, ok := s.store.Destination(c.Country, c.Locale, c.Book, c.Region)
		if !ok {
			return "destination"
		}
		s.store.Route(c.ID, dest)
		return "ok"
	}
	if _, ok := d.Routes[c.ID]; !ok {
		return "unrouted"
	}
	if c.Parcel == "" {
		return "invalid"
	}
	old, taken := d.Parcels[c.Parcel]
	switch {
	case c.Op == "unpack":
		if !taken || old.ID != c.ID {
			return "unknown_parcel"
		}
		s.store.Remove(c.Parcel)
	case taken:
		return "duplicate"
	case c.Units < 1 || free < c.Units:
		return "capacity"
	default:
		s.store.Record(c.Parcel, forms.Parcel{ID: c.ID, Units: c.Units})
	}
	return "ok"
}
