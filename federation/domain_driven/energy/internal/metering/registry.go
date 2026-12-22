package metering

// registry owns the authority-wide namespaces. The indexes are rebuilt for
// each transaction and are used only to find an aggregate, never persisted.
type registry struct {
	meters   map[string]*meter
	readings map[string]observation
	windows  map[string]settlement
}

type observation struct {
	meterID string
	slot    int
	reading *reading
}

type settlement struct {
	meterID string
	window  *window
}

func index(meters map[string]*meter) registry {
	reg := registry{meters, make(map[string]observation), make(map[string]settlement)}
	for id, m := range meters {
		for slot, history := range m.History {
			for _, r := range history {
				reg.readings[r.ID] = observation{id, slot, r}
			}
		}
		for key, w := range m.Windows {
			reg.windows[key] = settlement{id, w}
		}
	}
	return reg
}

type facilityLookup func(facility string) (unit, code string)

func (reg registry) install(id, facility, operator string, limit int, lookup facilityLookup) string {
	if reg.meters[id] != nil {
		return "duplicate"
	}
	for _, m := range reg.meters {
		if m.Facility == facility {
			return "duplicate"
		}
	}
	if limit < 1 || limit > 1_000_000 {
		return "invalid"
	}
	unit, code := lookup(facility)
	if code != "ok" {
		return code
	}
	reg.meters[id] = &meter{
		Facility: facility, Unit: unit, Operator: operator, Status: "online",
		Limit: limit, Generation: 1, History: make(map[int][]*reading), Windows: make(map[string]*window),
	}
	return "ok"
}
