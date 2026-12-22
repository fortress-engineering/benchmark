// Package metering coordinates device, reading and settlement operations.
package metering

import "network/group/energy/internal/telemetry"

type Facility struct{ Unit, Status string }
type Facilities interface {
	Facility(id string) (Facility, string)
}

type Service struct {
	Store     telemetry.Registry
	Directory Facilities
}

func (s Service) Install(id, facility, operator string, limit int) string {
	if s.Store.Meters[id] != nil {
		return "duplicate"
	}
	for _, m := range s.Store.Meters {
		if m.Facility == facility {
			return "duplicate"
		}
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	f, code := s.Directory.Facility(facility)
	if code != "" {
		return code
	}
	if f.Status != "operating" {
		return "conflict"
	}
	s.Store.Meters[id] = &telemetry.Meter{Facility: facility, Unit: f.Unit, Operator: operator, Status: "online", Limit: limit, Generation: 1}
	return ""
}

func (s Service) SetOnline(id string, online bool) string {
	m := s.Store.Meters[id]
	if m == nil {
		return "missing"
	}
	target := "isolated"
	if online {
		target = "online"
	}
	if m.Status == target {
		return "conflict"
	}
	m.Status = target
	return ""
}

func (s Service) Upgrade(id, actor string) string {
	m := s.Store.Meters[id]
	if m == nil {
		return "missing"
	}
	if m.Status != "isolated" || m.Generation != 1 {
		return "conflict"
	}
	if m.Operator != actor {
		return "denied"
	}
	s.Store.Upgrade(id)
	return ""
}

func (s Service) Packet(id, meter string, slot, version int, f telemetry.Flow) string {
	if s.Store.Readings[id] != nil {
		return "duplicate"
	}
	m := s.Store.Meters[meter]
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
	if s.Store.Occupied(meter, slot) {
		return "duplicate"
	}
	if version < 0 || version > 2 {
		return "invalid"
	}
	if version == 2 && m.Generation != 2 {
		return "upgrade"
	}
	if !m.Accepts(f) || (version < 2 && f.Export != 0) {
		return "invalid"
	}
	r := &telemetry.Reading{Meter: meter, Slot: slot, Status: m.Classify(f)}
	r.Record(m.Generation, f)
	s.Store.Readings[id] = r
	return ""
}

func (s Service) Adjust(id, ref, actor string, f telemetry.Flow) string {
	if s.Store.Readings[id] != nil {
		return "duplicate"
	}
	prior := s.Store.Readings[ref]
	if prior == nil {
		return "missing"
	}
	if prior.Status == "replaced" {
		return "conflict"
	}
	m := s.Store.Meters[prior.Meter]
	if m.Operator != actor {
		return "denied"
	}
	if prior.Slot <= m.Through {
		return "sealed"
	}
	if p := s.Store.Active(prior.Meter); p != nil && p.Contains(prior.Slot) {
		return "frozen"
	}
	if !m.Accepts(f) {
		return "invalid"
	}
	r := &telemetry.Reading{Meter: prior.Meter, Slot: prior.Slot, Previous: ref, Status: m.Classify(f)}
	r.Record(m.Generation, f)
	prior.Status = "replaced"
	s.Store.Readings[id] = r
	return ""
}

func (s Service) Validate(id, actor string) string {
	r := s.Store.Readings[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "suspect" {
		return "conflict"
	}
	if actor == s.Store.Meters[r.Meter].Operator {
		return "separation"
	}
	r.Status = "valid"
	return ""
}

func (s Service) Trace(id string) (map[string]*telemetry.Reading, string) {
	r := s.Store.Readings[id]
	if r == nil {
		return nil, "missing"
	}
	history := map[string]*telemetry.Reading{}
	for k, v := range s.Store.Readings {
		if v.Meter == r.Meter && v.Slot == r.Slot {
			history[k] = v
		}
	}
	return history, ""
}
