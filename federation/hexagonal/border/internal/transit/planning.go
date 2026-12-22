package transit

type Carrier struct {
	Dispatcher, Status string
	Capacity           int
}

type Shipment struct {
	Batch, License, Sender, Carrier, Status string
	Units, Day                              int
	Receiver                                string
	Arrived, Received, Price, Settlement    int
}

type ShippingMandates interface {
	SignShipment(id, mandate, unit, actor string, units int) string
}

func (l *Ledger) Carrier(id, dispatcher string, capacity int) string {
	if l.Carriers[id] != nil {
		return "duplicate"
	}
	if !positive(capacity) {
		return "invalid"
	}
	l.Carriers[id] = &Carrier{Dispatcher: dispatcher, Capacity: capacity, Status: "ready"}
	return ""
}

func (l *Ledger) Ground(id string) string {
	c := l.Carriers[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "ready" {
		return "conflict"
	}
	c.Status = "grounded"
	return ""
}

func (l *Ledger) Restore(id string) string {
	c := l.Carriers[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "grounded" {
		return "conflict"
	}
	c.Status = "ready"
	return ""
}

func (s *Shipment) require(state string) string {
	if s == nil {
		return "missing"
	}
	if s.Status != state {
		return "conflict"
	}
	return ""
}

func (l *Ledger) Book(id, batch, license string, units int, sender string) string {
	if l.Shipments[id] != nil {
		return "duplicate"
	}
	b := l.Batches[batch]
	if b == nil {
		return "missing"
	}
	if b.Status != "available" {
		return "conflict"
	}
	r := l.Rights[license]
	if r == nil {
		return "missing"
	}
	if r.Status != "active" {
		return "conflict"
	}
	if r.SKU != b.SKU {
		return "mismatch"
	}
	if r.Destination == b.Origin {
		return "domestic"
	}
	if r.Expiry < l.Today {
		return "expired"
	}
	if !positive(units) {
		return "invalid"
	}
	if units > b.Units-b.Held-b.Sent {
		return "shortage"
	}
	if units > r.Quota-r.Held-r.Sent {
		return "quota"
	}
	b.Held += units
	r.Held += units
	l.Shipments[id] = &Shipment{Batch: batch, License: license, Units: units, Sender: sender, Status: "planned"}
	return ""
}

func (s *Shipment) occupies(carrier string, day int) bool {
	if s.Carrier != carrier || s.Day != day {
		return false
	}
	switch s.Status {
	case "assigned", "securing", "loaded", "cancelling", "dispatching", "enroute":
		return true
	}
	return false
}

func (l *Ledger) Assign(id, carrier string, day int) string {
	s := l.Shipments[id]
	if failure := s.require("planned"); failure != "" {
		return failure
	}
	c := l.Carriers[carrier]
	if c == nil {
		return "missing"
	}
	if c.Status != "ready" {
		return "conflict"
	}
	if c.Dispatcher == s.Sender {
		return "separation"
	}
	if c.Capacity < s.Units {
		return "capacity"
	}
	for _, other := range l.Shipments {
		if other.occupies(carrier, day) {
			return "busy"
		}
	}
	if day < l.Today || day > l.Rights[s.License].Expiry {
		return "invalid"
	}
	s.Carrier, s.Day, s.Status = carrier, day, "assigned"
	return ""
}

func (l *Ledger) Unassign(id string) string {
	s := l.Shipments[id]
	if failure := s.require("assigned"); failure != "" {
		return failure
	}
	s.Carrier, s.Day, s.Status = "", 0, "planned"
	return ""
}

func (l *Ledger) Approve(id, mandate, unit, actor string, mandates ShippingMandates) string {
	s := l.Shipments[id]
	if failure := s.require("assigned"); failure != "" {
		return failure
	}
	if l.Today != s.Day {
		return "stale"
	}
	if l.Rights[s.License].Status != "active" {
		return "conflict"
	}
	if actor == s.Sender || actor == l.Carriers[s.Carrier].Dispatcher {
		return "separation"
	}
	if failure := mandates.SignShipment(id, mandate, unit, actor, s.Units); failure != "" {
		return failure
	}
	s.Status = "securing"
	return ""
}
