// Package returns owns the shipped quantities and the right to grant a return.
package returns

import "errors"

type shipment struct {
	Units, Total, Quarantined int
}

func (s shipment) Remaining() int {
	return s.Units - s.Quarantined
}

// Allocate the difference of cumulative entitlements so splitting a return
// cannot change the final amount. A rejected allocation leaves no reservation.
func (s *shipment) allocate(units int) (int, error) {
	if units > s.Remaining() {
		return 0, errors.New("shortage")
	}
	after := s.Quarantined + units
	cents := s.Total*after/s.Units - s.Total*s.Quarantined/s.Units
	if cents == 0 {
		return 0, errors.New("dust")
	}
	s.Quarantined = after
	return cents, nil
}

type claim struct {
	OrderID string
	Units   int
}

// Register guards grant keys across all orders in the merchant's source cut.
type Register struct {
	Shipments map[string]shipment
	Claims    map[string]claim
}

func NewRegister() Register {
	return Register{Shipments: make(map[string]shipment), Claims: make(map[string]claim)}
}

func (r *Register) Import(id string, units, total int) error {
	if id == "" || units < 1 || units > 10_000 || total < 1 || total > 10_000_000_000 {
		return errors.New("invalid")
	}
	if _, exists := r.Shipments[id]; exists {
		return errors.New("duplicate")
	}
	r.Shipments[id] = shipment{Units: units, Total: total}
	return nil
}

// Granted is emitted only for a new claim. A successful replay emits nothing.
type Granted struct {
	Key   string
	Cents int
}

func (r *Register) Grant(key, id string, units int) (*Granted, error) {
	if key == "" || id == "" || units < 1 || units > 10_000 {
		return nil, errors.New("invalid")
	}
	request := claim{OrderID: id, Units: units}
	if original, exists := r.Claims[key]; exists {
		if original != request {
			return nil, errors.New("conflict")
		}
		return nil, nil
	}
	order, exists := r.Shipments[id]
	if !exists {
		return nil, errors.New("missing")
	}
	cents, err := order.allocate(units)
	if err != nil {
		return nil, err
	}
	r.Shipments[id] = order
	r.Claims[key] = request
	return &Granted{Key: key, Cents: cents}, nil
}
