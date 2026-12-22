// Package field models the facility dependency graph and field response.
package field

type Asset struct {
	Unit   string
	Active bool
}

type AssetRegister interface {
	Asset(id string) (Asset, string)
}

type Facility struct {
	Asset, Unit, Custodian, Kind, Status string
	Rate, Downtime                       int64
}

type Network struct {
	Now        int64
	Facilities map[string]*Facility
	// Edges point downstream so that exposure follows the direction of failure.
	Consumers map[string]map[string]bool
	Events    map[string]*Incident
}

func New() *Network {
	return &Network{Now: 1, Facilities: make(map[string]*Facility), Consumers: make(map[string]map[string]bool), Events: make(map[string]*Incident)}
}

func (n *Network) Commission(id, asset, custodian string, rate int64, kind string, register AssetRegister) string {
	if n.Facilities[id] != nil {
		return "duplicate"
	}
	for _, f := range n.Facilities {
		if f.Asset == asset {
			return "duplicate"
		}
	}
	if rate <= 0 || rate > 1_000_000 || (kind != "power" && kind != "data") {
		return "invalid"
	}
	a, code := register.Asset(asset)
	if code != "" {
		return code
	}
	if !a.Active {
		return "conflict"
	}
	n.Facilities[id] = &Facility{Asset: asset, Unit: a.Unit, Custodian: custodian, Kind: kind, Rate: rate, Status: "operating"}
	n.Consumers[id] = make(map[string]bool)
	return ""
}

func (n *Network) operating(id string) string {
	f := n.Facilities[id]
	if f == nil {
		return "missing"
	}
	if f.Status != "operating" {
		return "conflict"
	}
	return ""
}

func (n *Network) ChangeService(id string, suspend bool) string {
	f := n.Facilities[id]
	if f == nil {
		return "missing"
	}
	if suspend != (f.Status == "operating") {
		return "conflict"
	}
	if n.directIncident(id) {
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
	if code := n.operating(consumer); code != "" {
		return code
	}
	if code := n.operating(supplier); code != "" {
		return code
	}
	if n.Consumers[supplier][consumer] {
		return "duplicate"
	}
	if _, cycle := n.distances(consumer)[supplier]; cycle {
		return "cycle"
	}
	affected := n.affected()
	if affected[consumer] || affected[supplier] {
		return "busy"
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

// Breadth-first traversal visits each consumer once even in a diamond.
func (n *Network) distances(origins ...string) map[string]int {
	levels := make(map[string]int)
	queue := origins
	for _, id := range queue {
		levels[id] = 0
	}
	for i := 0; i < len(queue); i++ {
		id := queue[i]
		for next := range n.Consumers[id] {
			if _, seen := levels[next]; seen {
				continue
			}
			levels[next] = levels[id] + 1
			queue = append(queue, next)
		}
	}
	return levels
}

func (n *Network) Critical(id string) (map[string]int, string) {
	if code := n.operating(id); code != "" {
		return nil, code
	}
	result := n.distances(id)
	delete(result, id)
	return result, ""
}

func (n *Network) Impact() map[string][]string {
	impact := make(map[string][]string)
	for id, e := range n.Events {
		if e.Status == "closed" {
			continue
		}
		for facility := range n.distances(e.Facility) {
			impact[facility] = append(impact[facility], id)
		}
	}
	return impact
}

// For accounting only the union is needed. Seed one traversal with every open origin.
func (n *Network) affected() map[string]bool {
	var origins []string
	for _, e := range n.Events {
		if e.Status != "closed" {
			origins = append(origins, e.Facility)
		}
	}
	affected := make(map[string]bool)
	for id := range n.distances(origins...) {
		affected[id] = true
	}
	return affected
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

func (n *Network) Ledger() (active, affected int, loss int64) {
	for _, f := range n.Facilities {
		if f.Status == "operating" {
			active++
		}
		loss += f.Downtime * f.Rate
	}
	return active, len(n.affected()), loss
}
