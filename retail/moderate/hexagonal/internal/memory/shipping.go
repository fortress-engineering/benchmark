package memory

import (
	"orders/internal/forms"
	"orders/internal/tables"
)

func (*Inventory) Destination(country, locale, book, region string) (forms.Address, bool) {
	dir := tables.Directory{}
	a := forms.Address{Country: country, Region: region, Label: dir.Country(locale, country), Area: dir.Region(country, book, region)}
	return a, a.Label != "" && a.Area != ""
}
func (s *Inventory) Route(id string, a forms.Address) {
	if s.data.Routes == nil {
		s.data.Routes = map[string]forms.Address{}
	}
	s.data.Routes[id] = a
}
func (s *Inventory) Record(key string, p forms.Parcel) {
	if s.data.Parcels == nil {
		s.data.Parcels = map[string]forms.Parcel{}
	}
	s.data.Parcels[key] = p
}
func (s *Inventory) Remove(key string) { delete(s.data.Parcels, key) }
