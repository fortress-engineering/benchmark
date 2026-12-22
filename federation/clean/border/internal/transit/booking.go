package transit

import "network/group/border/internal/transit/model"

func (t Control) Carrier(id, actor string, capacity int) string {
	if t.Carriers[id] != nil {
		return "duplicate"
	}
	if capacity <= 0 || capacity > 1000000 {
		return "invalid"
	}
	t.Carriers[id] = &model.Carrier{Dispatcher: actor, Capacity: capacity, Status: "ready"}
	return ""
}
func (t Control) Ground(id string) string {
	c := t.Carriers[id]
	if err := c.Ready(); err != "" {
		return err
	}
	c.Status = "grounded"
	return ""
}
func (t Control) Restore(id string) string {
	c := t.Carriers[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "grounded" {
		return "conflict"
	}
	c.Status = "ready"
	return ""
}

func (t Control) rights(s *model.Shipment) model.Rights {
	return model.Rights{Batch: t.Batches[s.Batch], Right: t.Rights[s.License]}
}
func (t Control) Book(id, batch, license string, units int, sender string) string {
	if t.Shipments[id] != nil {
		return "duplicate"
	}
	s := &model.Shipment{Batch: batch, License: license, Units: units, Sender: sender, Status: "planned"}
	if err := t.rights(s).Book(t.Today, units); err != "" {
		return err
	}
	t.Shipments[id] = s
	return ""
}

func (t Control) Assign(id, carrier string, day int) string {
	s := t.Shipments[id]
	if err := s.Require("planned"); err != "" {
		return err
	}
	c := t.Carriers[carrier]
	if err := c.Ready(); err != "" {
		return err
	}
	if c.Dispatcher == s.Sender {
		return "separation"
	}
	if c.Capacity < s.Units {
		return "capacity"
	}
	for _, other := range t.Shipments {
		if other.Occupies(carrier, day) {
			return "busy"
		}
	}
	if day < t.Today || day > t.Rights[s.License].Expiry {
		return "invalid"
	}
	s.Status, s.Day, s.Carrier = "assigned", day, carrier
	return ""
}
func (t Control) Unassign(id string) string {
	s := t.Shipments[id]
	if err := s.Require("assigned"); err != "" {
		return err
	}
	s.Status, s.Day, s.Carrier = "planned", 0, ""
	return ""
}
func (t Control) Approve(id, ref, unit, actor string) string {
	s := t.Shipments[id]
	if err := s.Require("assigned"); err != "" {
		return err
	}
	if s.Day != t.Today {
		return "stale"
	}
	if err := t.Rights[s.License].Active(); err != "" {
		return err
	}
	if !s.Independent(actor, t.Carriers[s.Carrier].Dispatcher) {
		return "separation"
	}
	if err := t.Partners.SignShipment(id, ref, unit, actor, s.Units); err != "" {
		return err
	}
	s.Status = "securing"
	return ""
}

func (t Control) Cancel(id string) string {
	s := t.Shipments[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "planned" && s.Status != "assigned" {
		return "conflict"
	}
	t.rights(s).Release(s.Units)
	s.Status = "cancelled"
	return ""
}
