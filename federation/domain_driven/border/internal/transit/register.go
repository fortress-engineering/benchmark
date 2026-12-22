package transit

type register struct {
	Today     int
	Batches   map[string]*batch
	Licenses  map[string]*license
	Carriers  map[string]*carrier
	Shipments map[string]*shipment
}

func openRegister() register {
	return register{Today: 1, Batches: map[string]*batch{}, Licenses: map[string]*license{}, Carriers: map[string]*carrier{}, Shipments: map[string]*shipment{}}
}

func positive(n int) bool { return n >= 1 && n <= 1000000 }

func (r *register) advance(day int) string {
	if day <= r.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	r.Today = day
	return ""
}

type carrier struct {
	Dispatcher, Status string
	Capacity           int
}

func (r register) enroll(id, dispatcher string, capacity int) string {
	if r.Carriers[id] != nil {
		return "duplicate"
	}
	if !positive(capacity) {
		return "invalid"
	}
	r.Carriers[id] = &carrier{Dispatcher: dispatcher, Status: "ready", Capacity: capacity}
	return ""
}

func (c *carrier) restore(ready bool) string {
	if c == nil {
		return "missing"
	}
	if ready == (c.Status == "ready") {
		return "conflict"
	}
	if ready {
		c.Status = "ready"
	} else {
		c.Status = "grounded"
	}
	return ""
}

func (r register) book(id, batchID, licenseID string, units int, sender string) string {
	if r.Shipments[id] != nil {
		return "duplicate"
	}
	p := rights{r.Batches[batchID], r.Licenses[licenseID]}
	if err := p.hold(units, r.Today); err != "" {
		return err
	}
	r.Shipments[id] = &shipment{ID: id, Batch: batchID, License: licenseID, Units: units, Sender: sender, Status: "planned"}
	return ""
}

func (r register) occupied(carrier string, day int) bool {
	for _, s := range r.Shipments {
		if s.Carrier == carrier && s.Day == day {
			switch s.Status {
			case "assigned", "securing", "loaded", "cancelling", "dispatching", "enroute":
				return true
			}
		}
	}
	return false
}

func (r register) assign(id, carrier string, day int) string {
	s := r.Shipments[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "planned" {
		return "conflict"
	}
	c := r.Carriers[carrier]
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
	if r.occupied(carrier, day) {
		return "busy"
	}
	if day < r.Today || day > r.Licenses[s.License].Expiry {
		return "invalid"
	}
	s.Carrier, s.Day, s.Status = carrier, day, "assigned"
	return ""
}
