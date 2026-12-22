// Package telemetry models interval history and settlement periods.
package telemetry

type Meter struct {
	Facility, Unit, Operator, Status string
	Limit, Generation, Through       int
}

type Flow struct{ Import, Export int }

func (f Flow) Net() int { return f.Import - f.Export }

func (m Meter) Accepts(f Flow) bool {
	return f.Import >= 0 && f.Import <= m.Limit && f.Export >= 0 && f.Export <= m.Limit && (m.Generation == 2 || f.Export == 0)
}

func (m Meter) Classify(f Flow) string {
	net := f.Net()
	if net*5 > 4*m.Limit || -net*5 > 4*m.Limit {
		return "suspect"
	}
	return "valid"
}

// Exactly one of Scalar and Directional is populated, even for zero flows.
type Reading struct {
	Meter, Previous, Status string
	Slot                    int
	Scalar                  *int  `json:",omitempty"`
	Directional             *Flow `json:",omitempty"`
}

func (r Reading) Energy() Flow {
	if r.Scalar != nil {
		return Flow{Import: *r.Scalar}
	}
	return *r.Directional
}

func (r *Reading) Record(generation int, f Flow) {
	if generation == 1 {
		r.Scalar = &f.Import
		return
	}
	r.Scalar = nil
	r.Directional = &f
}

type Registry struct {
	Meters   map[string]*Meter
	Readings map[string]*Reading
	Periods  map[string]*Period
}

func NewRegistry() Registry {
	return Registry{map[string]*Meter{}, map[string]*Reading{}, map[string]*Period{}}
}

func (s Registry) Upgrade(id string) {
	for _, r := range s.Readings {
		if r.Meter == id {
			r.Record(2, r.Energy())
		}
	}
	s.Meters[id].Generation = 2
}

func (s Registry) Occupied(meter string, slot int) bool {
	for _, r := range s.Readings {
		if r.Meter == meter && r.Slot == slot && r.Status != "replaced" {
			return true
		}
	}
	return false
}

func (s Registry) Active(meter string) *Period {
	for _, p := range s.Periods {
		if p.Meter == meter && (p.Status == "open" || p.Status == "proposed") {
			return p
		}
	}
	return nil
}
