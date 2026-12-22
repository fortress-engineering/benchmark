// Package field owns operational time, dependencies and field incidents.
package field

import "sort"

type Facility struct {
	Asset, Unit, Custodian, Kind, Status string
	Rate, Downtime                       int64
}

type Network struct {
	Now        int64
	Facilities map[string]*Facility
	// Indexed by supplier so disruption propagates in the traversal direction.
	Consumers map[string]map[string]bool
	Incidents map[string]*Incident
}

func New() *Network {
	return &Network{Now: 1, Facilities: map[string]*Facility{}, Consumers: map[string]map[string]bool{}, Incidents: map[string]*Incident{}}
}

func (n *Network) CheckSite(id string, facility Facility) string {
	if n.Facilities[id] != nil {
		return "duplicate"
	}
	for _, existing := range n.Facilities {
		if existing.Asset == facility.Asset {
			return "duplicate"
		}
	}
	if facility.Rate < 1 || facility.Rate > 1_000_000 || (facility.Kind != "power" && facility.Kind != "data") {
		return "invalid"
	}
	return ""
}

func (n *Network) Commission(id string, facility Facility, active bool) string {
	if code := n.CheckSite(id, facility); code != "" {
		return code
	}
	if !active {
		return "conflict"
	}
	facility.Status = "operating"
	n.Facilities[id] = &facility
	return ""
}

func (n *Network) Operating(id string) string {
	f := n.Facilities[id]
	if f == nil {
		return "missing"
	}
	if f.Status != "operating" {
		return "conflict"
	}
	return ""
}

func (n *Network) SetSuspended(id string, suspend bool) string {
	f := n.Facilities[id]
	if f == nil {
		return "missing"
	}
	if suspend != (f.Status == "operating") {
		return "conflict"
	}
	if n.hasOpenIncident(id) {
		return "busy"
	}
	if len(n.Consumers[id]) > 0 {
		return "linked"
	}
	for _, consumers := range n.Consumers {
		if consumers[id] {
			return "linked"
		}
	}
	if suspend {
		f.Status = "suspended"
	} else {
		f.Status = "operating"
	}
	return ""
}

func (n *Network) Depend(consumer, supplier string) string {
	if code := n.Operating(consumer); code != "" {
		return code
	}
	if code := n.Operating(supplier); code != "" {
		return code
	}
	if n.Consumers[supplier][consumer] {
		return "duplicate"
	}
	if _, cycle := n.distances([]string{consumer})[supplier]; cycle {
		return "cycle"
	}
	affected := n.affected()
	if _, busy := affected[consumer]; busy {
		return "busy"
	}
	if _, busy := affected[supplier]; busy {
		return "busy"
	}
	if n.Consumers[supplier] == nil {
		n.Consumers[supplier] = map[string]bool{}
	}
	n.Consumers[supplier][consumer] = true
	return ""
}

func (n *Network) Isolate(consumer, supplier string) string {
	if !n.Consumers[supplier][consumer] {
		return "missing"
	}
	delete(n.Consumers[supplier], consumer)
	return ""
}

// Breadth-first search includes the origins at distance zero. When only the
// union is needed, seed the same queue with all origins and visit each once.
func (n *Network) distances(origins []string) map[string]int {
	hops := map[string]int{}
	queue := make([]string, 0, len(origins))
	for _, id := range origins {
		hops[id] = 0
		queue = append(queue, id)
	}
	for head := 0; head < len(queue); head++ {
		id := queue[head]
		for next := range n.Consumers[id] {
			if _, seen := hops[next]; seen {
				continue
			}
			hops[next] = hops[id] + 1
			queue = append(queue, next)
		}
	}
	return hops
}

func (n *Network) Critical(id string) (map[string]int, string) {
	if code := n.Operating(id); code != "" {
		return nil, code
	}
	hops := n.distances([]string{id})
	delete(hops, id)
	return hops, ""
}

func (n *Network) affected() map[string]int {
	var origins []string
	for _, incident := range n.Incidents {
		if incident.Status != "closed" {
			origins = append(origins, incident.Facility)
		}
	}
	return n.distances(origins)
}

func (n *Network) Impact() map[string][]string {
	impact := map[string][]string{}
	for id, incident := range n.Incidents {
		if incident.Status == "closed" {
			continue
		}
		for location := range n.distances([]string{incident.Facility}) {
			impact[location] = append(impact[location], id)
		}
	}
	for _, ids := range impact {
		sort.Strings(ids)
	}
	return impact
}

func (n *Network) Advance(hour int64) string {
	if hour <= n.Now {
		return "stale"
	}
	if hour > 1_000_000 {
		return "invalid"
	}
	for id := range n.affected() {
		n.Facilities[id].Downtime += hour - n.Now
	}
	n.Now = hour
	return ""
}

type Ledger struct {
	Now, Loss        int64
	Active, Affected int
}

func (n *Network) Ledger() Ledger {
	total := Ledger{Now: n.Now, Affected: len(n.affected())}
	for _, f := range n.Facilities {
		if f.Status == "operating" {
			total.Active++
		}
		total.Loss += f.Downtime * f.Rate
	}
	return total
}
