package entity

import "orders/internal/forms"

// Manifest owns packing invariants, independent of requests and presentation.
type Manifest struct {
	records forms.Dispatch
	counts  map[string]int
}

func (m Manifest) View() forms.Dispatch { return m.records }
func (m Manifest) Ready(id string, n int) bool {
	_, ok := m.records.Routes[id]
	return !ok || m.counts[id] == n
}
func (m *Manifest) Route(id string, to forms.Address) string {
	if m.counts[id] > 0 {
		return "conflict"
	}
	if to.Label == "" || to.Area == "" {
		return "destination"
	}
	if m.records.Routes == nil {
		m.records.Routes = map[string]forms.Address{}
	}
	m.records.Routes[id] = to
	return "ok"
}
func (m *Manifest) Pack(id, key string, n, limit int, remove bool) string {
	if _, ok := m.records.Routes[id]; !ok {
		return "unrouted"
	}
	if key == "" {
		return "invalid"
	}
	prev, ok := m.records.Parcels[key]
	if remove {
		if !ok || prev.ID != id {
			return "unknown_parcel"
		}
		delete(m.records.Parcels, key)
		m.counts[id] -= prev.Units
		return "ok"
	}
	if ok {
		return "duplicate"
	}
	if n <= 0 || n > limit-m.counts[id] {
		return "capacity"
	}
	if m.counts == nil {
		m.counts = map[string]int{}
		m.records.Parcels = map[string]forms.Parcel{}
	}
	m.counts[id] += n
	m.records.Parcels[key] = forms.Parcel{ID: id, Units: n}
	return "ok"
}
