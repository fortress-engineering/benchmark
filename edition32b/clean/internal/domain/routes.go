package domain

import "container/heap"

type Terminal struct {
	Kind     string
	Capacity int
	Unloaded map[int]int
}

func validLoadKind(kind string) bool { return kind == "dry" || kind == "cold" }

func NewTerminal(kind string, capacity int) (*Terminal, Fault) {
	if !validLoadKind(kind) || capacity < 1 || capacity > 1_000_000 {
		return nil, Invalid
	}
	return &Terminal{Kind: kind, Capacity: capacity, Unloaded: make(map[int]int)}, ""
}

func (t *Terminal) Supports(kind string) bool { return kind == "dry" || t.Kind == "cold" }

type Lane struct {
	Origin, Destination  string
	Days, Toll, Distance int
	Blocked              bool
}

func (l Lane) Valid() bool {
	return l.Origin != l.Destination && l.Days >= 1 && l.Days <= 60 && l.Toll >= 1 && l.Toll <= 1_000_000 && l.Distance >= 1 && l.Distance <= 10_000
}

func (l *Lane) SetEmbargo(block bool) Fault {
	if l.Blocked == block {
		return Conflict
	}
	l.Blocked = block
	return ""
}

type Route struct {
	Days, Toll, Distance int
	Lanes                []string
}

type suffix struct {
	site, first string
	days, toll  int
}

func (r *suffix) better(other *suffix) bool {
	if r.days != other.days {
		return r.days < other.days
	}
	if r.toll != other.toll {
		return r.toll < other.toll
	}
	return r.first < other.first
}

type frontier []*suffix

func (q frontier) Len() int           { return len(q) }
func (q frontier) Less(i, j int) bool { return q[i].better(q[j]) }
func (q frontier) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *frontier) Push(v any)        { *q = append(*q, v.(*suffix)) }
func (q *frontier) Pop() any {
	old := *q
	last := len(old) - 1
	v := old[last]
	old[last] = nil
	*q = old[:last]
	return v
}

type RoadNetwork struct {
	Terminals map[string]*Terminal
	Lanes     map[string]*Lane
}

// Search backwards. Positive transit times finalize the optimal suffix
// for each next stop first. Unique outgoing lane IDs then break ties
// without having to copy whole routes for intermediate terminals.
func (n RoadNetwork) Path(from, to, kind string) (*Route, Fault) {
	if from == to || !validLoadKind(kind) {
		return nil, Invalid
	}
	if !n.Terminals[to].Supports(kind) {
		return nil, "unreachable"
	}
	incoming := make(map[string][]string)
	for id, l := range n.Lanes {
		if !l.Blocked && n.Terminals[l.Origin].Supports(kind) {
			incoming[l.Destination] = append(incoming[l.Destination], id)
		}
	}
	q := frontier{{site: to}}
	best := map[string]*suffix{to: q[0]}
	for len(q) > 0 {
		a := heap.Pop(&q).(*suffix)
		if best[a.site] != a {
			continue
		}
		if a.site == from {
			r := &Route{Days: a.days, Toll: a.toll}
			for site := from; site != to; {
				id := best[site].first
				r.Lanes = append(r.Lanes, id)
				r.Distance += n.Lanes[id].Distance
				site = n.Lanes[id].Destination
			}
			return r, ""
		}
		for _, id := range incoming[a.site] {
			l := n.Lanes[id]
			next := &suffix{site: l.Origin, first: id, days: a.days + l.Days, toll: a.toll + l.Toll}
			if prior := best[l.Origin]; prior != nil && !next.better(prior) {
				continue
			}
			best[next.site] = next
			heap.Push(&q, next)
		}
	}
	return nil, "unreachable"
}
