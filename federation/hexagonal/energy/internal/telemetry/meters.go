// Package telemetry owns device lifecycles, interval history and settlement.
package telemetry

type Facility struct {
	Unit      string
	Operating bool
}

type Facilities interface {
	Facility(id string) (Facility, string)
}

type Registry struct {
	Meters   map[string]*Meter
	Readings map[string]*Reading
	Windows  map[string]*Window
}

func New() *Registry {
	return &Registry{map[string]*Meter{}, map[string]*Reading{}, map[string]*Window{}}
}

type Meter struct {
	Facility, Unit, Operator, Status string
	Limit                            int64
	Generation, Through              int
	Pending                          string
	Current                          map[int]string
	// All samples are retained by reading ID, including superseded intervals.
	Scalar      map[string]int64
	Directional map[string]Flow
}

type Flow struct{ Import, Export int64 }

func (f Flow) Net() int64 { return f.Import - f.Export }

type Reading struct {
	Meter            string
	Slot             int
	Previous, Status string
}

func (s *Registry) Install(facilities Facilities, id, facility, operator string, limit int64) string {
	if s.Meters[id] != nil {
		return "duplicate"
	}
	for _, m := range s.Meters {
		if m.Facility == facility {
			return "duplicate"
		}
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	site, err := facilities.Facility(facility)
	if err != "" {
		return err
	}
	if !site.Operating {
		return "conflict"
	}
	s.Meters[id] = &Meter{Facility: facility, Unit: site.Unit, Operator: operator, Limit: limit, Generation: 1, Status: "online", Current: map[int]string{}, Scalar: map[string]int64{}}
	return ""
}

func (s *Registry) Isolate(id string) string {
	m := s.Meters[id]
	if m == nil {
		return "missing"
	}
	if m.Status != "online" {
		return "conflict"
	}
	m.Status = "isolated"
	return ""
}

func (s *Registry) Reconnect(id string) string {
	m := s.Meters[id]
	if m == nil {
		return "missing"
	}
	if m.Status != "isolated" {
		return "conflict"
	}
	m.Status = "online"
	return ""
}

func (s *Registry) Upgrade(id, actor string) string {
	m := s.Meters[id]
	if m == nil {
		return "missing"
	}
	if m.Status != "isolated" || m.Generation != 1 {
		return "conflict"
	}
	if actor != m.Operator {
		return "denied"
	}
	m.Directional = make(map[string]Flow, len(m.Scalar))
	for reading, amount := range m.Scalar {
		m.Directional[reading] = Flow{Import: amount}
	}
	m.Scalar = nil
	m.Generation = 2
	return ""
}

func (m *Meter) Sample(id string) Flow {
	if m.Generation == 1 {
		return Flow{Import: m.Scalar[id]}
	}
	return m.Directional[id]
}

func (m *Meter) accepts(f Flow, version int) string {
	if version < 0 || version > 2 {
		return "invalid"
	}
	if version == 2 && m.Generation < 2 {
		return "upgrade"
	}
	if f.Import < 0 || f.Import > m.Limit || f.Export < 0 || f.Export > m.Limit || version != 2 && f.Export != 0 {
		return "invalid"
	}
	return ""
}

func (s *Registry) record(id, meter string, slot int, f Flow, estimated bool) {
	m := s.Meters[meter]
	state := "valid"
	if estimated {
		state = "estimated"
	} else if net := f.Net() * 5; net > m.Limit*4 || net < -m.Limit*4 {
		state = "suspect"
	}
	previous := m.Current[slot]
	if previous != "" {
		s.Readings[previous].Status = "replaced"
	}
	s.Readings[id] = &Reading{Meter: meter, Slot: slot, Previous: previous, Status: state}
	m.Current[slot] = id
	if m.Generation == 1 {
		m.Scalar[id] = f.Import
	} else {
		m.Directional[id] = f
	}
}

func (s *Registry) Packet(id, meter string, slot, version int, f Flow) string {
	if s.Readings[id] != nil {
		return "duplicate"
	}
	m := s.Meters[meter]
	if m == nil {
		return "missing"
	}
	if m.Status != "online" {
		return "conflict"
	}
	if slot < 1 || slot > 1000000 {
		return "invalid"
	}
	if slot <= m.Through {
		return "sealed"
	}
	if m.Current[slot] != "" {
		return "duplicate"
	}
	if err := m.accepts(f, version); err != "" {
		return err
	}
	s.record(id, meter, slot, f, false)
	return ""
}

func (s *Registry) Adjust(id, ref, actor string, f Flow) string {
	if s.Readings[id] != nil {
		return "duplicate"
	}
	r := s.Readings[ref]
	if r == nil {
		return "missing"
	}
	if r.Status == "replaced" {
		return "conflict"
	}
	m := s.Meters[r.Meter]
	if actor != m.Operator {
		return "denied"
	}
	if r.Slot <= m.Through {
		return "sealed"
	}
	if w := s.Windows[m.Pending]; w != nil && w.contains(r.Slot) {
		return "frozen"
	}
	if err := m.accepts(f, m.Generation); err != "" {
		return err
	}
	s.record(id, r.Meter, r.Slot, f, false)
	return ""
}

func (s *Registry) Validate(id, actor string) string {
	r := s.Readings[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "suspect" {
		return "conflict"
	}
	if actor == s.Meters[r.Meter].Operator {
		return "separation"
	}
	r.Status = "valid"
	return ""
}

func (s *Registry) Trace(id string) (map[string]*Reading, string) {
	r := s.Readings[id]
	if r == nil {
		return nil, "missing"
	}
	chain := map[string]*Reading{}
	for head := s.Meters[r.Meter].Current[r.Slot]; head != ""; head = s.Readings[head].Previous {
		chain[head] = s.Readings[head]
	}
	return chain, ""
}
