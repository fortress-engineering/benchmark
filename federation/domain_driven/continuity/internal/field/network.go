// Package field models the operating network. Dependencies and the response
// register form one consistency boundary for clock ticks and crew allocation.
package field

type facility struct {
	Asset, Unit, Custodian string
	Rate                   int64
	Kind, Status           string
	Downtime               int
}

type network struct {
	Now        int
	Facilities map[string]*facility
	Consumers  map[string]map[string]bool // supplier -> immediate consumers
	Incidents  map[string]*incident
}

func newNetwork() *network {
	return &network{
		Now: 1, Facilities: make(map[string]*facility),
		Consumers: make(map[string]map[string]bool), Incidents: make(map[string]*incident),
	}
}

func (n *network) commission(id, assetID, custodian, kind string, rate int64, read assetLookup) string {
	if n.Facilities[id] != nil {
		return "duplicate"
	}
	for _, f := range n.Facilities {
		if f.Asset == assetID {
			return "duplicate"
		}
	}
	if rate < 1 || rate > 1_000_000 || (kind != "power" && kind != "data") {
		return "invalid"
	}
	asset, code := read(assetID)
	if code != "ok" {
		return code
	}
	if !asset.Active {
		return "conflict"
	}
	n.Facilities[id] = &facility{
		Asset: assetID, Unit: asset.Unit, Custodian: custodian,
		Rate: rate, Kind: kind, Status: "operating",
	}
	n.Consumers[id] = make(map[string]bool)
	return "ok"
}

func (n *network) operating(id string) string {
	f := n.Facilities[id]
	if f == nil {
		return "missing"
	}
	if f.Status != "operating" {
		return "conflict"
	}
	return "ok"
}

func (n *network) changeService(id string, suspend bool) string {
	f := n.Facilities[id]
	if f == nil {
		return "missing"
	}
	if suspend != (f.Status == "operating") {
		return "conflict"
	}
	if n.hasDirectIncident(id) {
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
	return "ok"
}

func (n *network) depend(consumer, supplier string) string {
	if code := n.operating(consumer); code != "ok" {
		return code
	}
	if code := n.operating(supplier); code != "ok" {
		return code
	}
	if n.Consumers[supplier][consumer] {
		return "duplicate"
	}
	if _, reachesSupplier := n.distances(consumer)[supplier]; reachesSupplier {
		return "cycle"
	}
	affected := n.affected()
	if _, hit := affected[consumer]; hit {
		return "busy"
	}
	if _, hit := affected[supplier]; hit {
		return "busy"
	}
	n.Consumers[supplier][consumer] = true
	return "ok"
}

func (n *network) isolate(consumer, supplier string) string {
	if !n.Consumers[supplier][consumer] {
		return "missing"
	}
	delete(n.Consumers[supplier], consumer)
	return "ok"
}

// A multi-source breadth-first traversal counts a location only once, even
// on converging routes or with several origins in the same component.
func (n *network) distances(origins ...string) map[string]int {
	distance := make(map[string]int)
	for _, origin := range origins {
		distance[origin] = 0
	}
	queue := origins
	for i := 0; i < len(queue); i++ {
		supplier := queue[i]
		for consumer := range n.Consumers[supplier] {
			if _, seen := distance[consumer]; !seen {
				distance[consumer] = distance[supplier] + 1
				queue = append(queue, consumer)
			}
		}
	}
	return distance
}

func (n *network) affected() map[string]int {
	var origins []string
	for _, event := range n.Incidents {
		if event.Status != "closed" {
			origins = append(origins, event.Origin)
		}
	}
	return n.distances(origins...)
}

func (n *network) impact() map[string][]string {
	causes := make(map[string][]string)
	for id, event := range n.Incidents {
		if event.Status != "closed" {
			for consumer := range n.distances(event.Origin) {
				causes[consumer] = append(causes[consumer], id)
			}
		}
	}
	return causes
}

func (n *network) advance(hour int) string {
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
	return "ok"
}

func (n *network) ledger() (active, affected int, loss int64) {
	for _, f := range n.Facilities {
		if f.Status == "operating" {
			active++
		}
		loss += int64(f.Downtime) * f.Rate
	}
	return active, len(n.affected()), loss
}
