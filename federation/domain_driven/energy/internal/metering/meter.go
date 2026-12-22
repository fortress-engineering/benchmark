package metering

type meter struct {
	Facility, Unit, Operator, Status string
	Limit, Generation, Through       int
	History                          map[int][]*reading
	Windows                          map[string]*window
}

// A history has exactly one live tip. Appending a correction preserves
// the identity and original energy of every previous observation.
type reading struct {
	ID, Status  string
	Scalar      *int  `json:",omitempty"`
	Directional *flow `json:",omitempty"`
}

type flow struct{ Import, Export int }

func (f flow) net() int { return f.Import - f.Export }

func (r *reading) energy() flow {
	if r.Scalar != nil {
		return flow{Import: *r.Scalar}
	}
	return *r.Directional
}

func (m *meter) current(slot int) *reading {
	versions := m.History[slot]
	if len(versions) == 0 {
		return nil
	}
	return versions[len(versions)-1]
}

func (m *meter) isolate() string {
	if m.Status != "online" {
		return "conflict"
	}
	m.Status = "isolated"
	return "ok"
}

func (m *meter) reconnect() string {
	if m.Status != "isolated" {
		return "conflict"
	}
	m.Status = "online"
	return "ok"
}

func (m *meter) upgrade(actor string) string {
	if m.Status != "isolated" || m.Generation != 1 {
		return "conflict"
	}
	if actor != m.Operator {
		return "denied"
	}
	for _, versions := range m.History {
		for _, r := range versions {
			r.Directional = &flow{Import: *r.Scalar}
			r.Scalar = nil
		}
	}
	m.Generation = 2
	return "ok"
}

func (m *meter) packet(id string, slot, version int, f flow) string {
	if m.Status != "online" {
		return "conflict"
	}
	if slot < 1 || slot > 1_000_000 {
		return "invalid"
	}
	if slot <= m.Through {
		return "sealed"
	}
	if m.current(slot) != nil {
		return "duplicate"
	}
	if version < 0 || version > 2 {
		return "invalid"
	}
	if version == 2 && m.Generation != 2 {
		return "upgrade"
	}
	if version < 2 && f.Export != 0 {
		return "invalid"
	}
	return m.record(id, slot, f, false)
}

func (m *meter) adjust(id, actor string, slot int, prior *reading, f flow) string {
	if prior.Status == "replaced" {
		return "conflict"
	}
	if actor != m.Operator {
		return "denied"
	}
	if slot <= m.Through {
		return "sealed"
	}
	if w := m.pending(); w != nil && w.contains(slot) {
		return "frozen"
	}
	return m.record(id, slot, f, false)
}

func (m *meter) record(id string, slot int, f flow, estimated bool) string {
	if f.Import < 0 || f.Import > m.Limit || f.Export < 0 || f.Export > m.Limit || (m.Generation == 1 && f.Export != 0) {
		return "invalid"
	}
	r := &reading{ID: id, Status: "valid"}
	if estimated {
		r.Status = "estimated"
	} else if 5*f.net() > 4*m.Limit || 5*f.net() < -4*m.Limit {
		r.Status = "suspect"
	}
	if m.Generation == 1 {
		r.Scalar = &f.Import
	} else {
		r.Directional = &f
	}
	if current := m.current(slot); current != nil {
		current.Status = "replaced"
	}
	m.History[slot] = append(m.History[slot], r)
	return "ok"
}

func (m *meter) validate(r *reading, actor string) string {
	if r.Status != "suspect" {
		return "conflict"
	}
	if actor == m.Operator {
		return "separation"
	}
	r.Status = "valid"
	return "ok"
}
