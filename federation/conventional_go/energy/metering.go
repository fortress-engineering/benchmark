package energy

import (
	"fmt"

	"network/wire"
)

type registry struct {
	Meters   map[string]*meter
	Readings map[string]*reading
	Windows  map[string]*window
}

type meter struct {
	Facility, Unit, Operator, Status string
	Limit                            int64
	Generation, Through              int
}

type flows struct{ Import, Export int64 }

type reading struct {
	Meter, Previous, Status string
	Slot                    int
	// Generation 1 stores a scalar even for zero consumption. Generation 2
	// instead persists a pair for every reading, including superseded ones.
	Consumption *int64 `json:",omitempty"`
	Directional *flows `json:",omitempty"`
}

func (r *reading) energy() flows {
	if r.Consumption != nil {
		return flows{Import: *r.Consumption}
	}
	return *r.Directional
}

func (r *reading) store(generation int, energy flows) {
	if generation == 1 {
		r.Consumption = &energy.Import
	} else {
		r.Consumption = nil
		r.Directional = &energy
	}
}

// Metering records telemetry and freezes reviewed periods.
func Metering(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s registry
	if previous == nil {
		s.Meters = make(map[string]*meter)
		s.Readings = make(map[string]*reading)
		s.Windows = make(map[string]*window)
	} else {
		decode(previous, &s)
		if s.Meters == nil || s.Readings == nil || s.Windows == nil {
			panic("invalid metering snapshot")
		}
		for _, r := range s.Readings {
			m := s.Meters[r.Meter]
			if m == nil || (r.Consumption != nil) != (m.Generation == 1) || (r.Directional != nil) != (m.Generation == 2) {
				panic("invalid reading storage")
			}
		}
	}
	return finish(previous, &s, s.apply(c, call))
}

func (s *registry) apply(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "install":
		return s.install(c, call)
	case "isolate", "reconnect", "instrument", "upgrade":
		return s.device(c)
	case "packet":
		return s.packet(c)
	case "adjust":
		return s.adjust(c)
	case "reading", "validate", "trace":
		return s.interval(c)
	case "window":
		return s.open(c)
	case "estimate":
		return s.estimate(c)
	case "gaps", "cancel", "propose", "seal", "period", "consumption", "series":
		return s.period(c)
	default:
		return result("unknown")
	}
}

func (s *registry) install(c wire.Command, call wire.Call) wire.Result {
	if s.Meters[c.ID] != nil {
		return result("duplicate")
	}
	for _, m := range s.Meters {
		if m.Facility == c.Ref {
			return result("duplicate")
		}
	}
	if c.Amount < 1 || c.Amount > 1_000_000 {
		return result("invalid")
	}
	facility, r := projection(call, "outage", "facility", c.Ref, 7)
	if r.Code != "ok" {
		return r
	}
	if facility[5] != "operating" {
		return result("conflict")
	}
	s.Meters[c.ID] = &meter{Facility: c.Ref, Unit: facility[1], Operator: c.Actor, Limit: int64(c.Amount), Status: "online", Generation: 1}
	return result("ok")
}

func (s *registry) device(c wire.Command) wire.Result {
	m := s.Meters[c.ID]
	if m == nil {
		return result("missing")
	}
	switch c.Op {
	case "instrument":
		return row(c.ID, "%s:%s:%s:%s:%d:%d:%d", m.Facility, m.Unit, m.Operator, m.Status, m.Limit, m.Generation, m.Through)
	case "isolate":
		if m.Status != "online" {
			return result("conflict")
		}
		m.Status = "isolated"
	case "reconnect":
		if m.Status != "isolated" {
			return result("conflict")
		}
		m.Status = "online"
	case "upgrade":
		if m.Status != "isolated" || m.Generation != 1 {
			return result("conflict")
		}
		if c.Actor != m.Operator {
			return result("denied")
		}
		for _, r := range s.Readings {
			if r.Meter == c.ID {
				r.store(2, r.energy())
			}
		}
		m.Generation = 2
	}
	return result("ok")
}

func (m *meter) classify(f flows, legacy bool) string {
	if f.Import < 0 || f.Export < 0 || f.Import > m.Limit || f.Export > m.Limit || (legacy && f.Export != 0) {
		return "invalid"
	}
	net := f.Import - f.Export
	if 5*net > 4*m.Limit || -5*net > 4*m.Limit {
		return "suspect"
	}
	return "valid"
}

func (s *registry) occupied(id string, slot int) bool {
	for _, r := range s.Readings {
		if r.Meter == id && r.Slot == slot && r.Status != "replaced" {
			return true
		}
	}
	return false
}

func (s *registry) packet(c wire.Command) wire.Result {
	if s.Readings[c.ID] != nil {
		return result("duplicate")
	}
	m := s.Meters[c.Ref]
	if m == nil {
		return result("missing")
	}
	if m.Status != "online" {
		return result("conflict")
	}
	if c.Day < 1 || c.Day > 1_000_000 {
		return result("invalid")
	}
	if c.Day <= m.Through {
		return result("sealed")
	}
	if s.occupied(c.Ref, c.Day) {
		return result("duplicate")
	}
	if c.Version < 0 || c.Version > 2 {
		return result("invalid")
	}
	if c.Version == 2 && m.Generation != 2 {
		return result("upgrade")
	}
	f := flows{int64(c.Amount), int64(c.Tax)}
	status := m.classify(f, c.Version != 2)
	if status == "invalid" {
		return result(status)
	}
	r := &reading{Meter: c.Ref, Slot: c.Day, Status: status}
	r.store(m.Generation, f)
	s.Readings[c.ID] = r
	return result("ok")
}

func (s *registry) adjust(c wire.Command) wire.Result {
	if s.Readings[c.ID] != nil {
		return result("duplicate")
	}
	old := s.Readings[c.Ref]
	if old == nil {
		return result("missing")
	}
	if old.Status == "replaced" {
		return result("conflict")
	}
	m := s.Meters[old.Meter]
	if c.Actor != m.Operator {
		return result("denied")
	}
	if old.Slot <= m.Through {
		return result("sealed")
	}
	if w := s.active(old.Meter); w != nil && w.contains(old.Slot) {
		return result("frozen")
	}
	f := flows{int64(c.Amount), int64(c.Tax)}
	status := m.classify(f, m.Generation == 1)
	if status == "invalid" {
		return result(status)
	}
	r := &reading{Meter: old.Meter, Slot: old.Slot, Status: status, Previous: c.Ref}
	r.store(m.Generation, f)
	s.Readings[c.ID] = r
	old.Status = "replaced"
	return result("ok")
}

func (s *registry) interval(c wire.Command) wire.Result {
	r := s.Readings[c.ID]
	if r == nil {
		return result("missing")
	}
	switch c.Op {
	case "reading":
		f := r.energy()
		net := f.Import - f.Export
		if c.Version == 1 {
			return row(c.ID, "%s:%d:%d:%s", r.Meter, r.Slot, net, r.Status)
		}
		return row(c.ID, "%s:%d:%d:%s:%d:%d", r.Meter, r.Slot, net, r.Status, f.Import, f.Export)
	case "validate":
		if r.Status != "suspect" {
			return result("conflict")
		}
		if c.Actor == s.Meters[r.Meter].Operator {
			return result("separation")
		}
		r.Status = "valid"
		return result("ok")
	default: // trace
		out := map[string]string{}
		for id, other := range s.Readings {
			if other.Meter == r.Meter && other.Slot == r.Slot {
				out[id] = fmt.Sprintf("%s:%s", identifier(other.Previous), other.Status)
			}
		}
		return rows(out)
	}
}
