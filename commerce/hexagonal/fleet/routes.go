package fleet

import (
	"container/heap"
	"network/application"
)

type Route struct {
	Days, Toll, Distance int
	Lanes                []string
}

type leg struct {
	site, next string
	days, toll int
}

func (a leg) earlier(b leg) bool {
	if a.days != b.days {
		return a.days < b.days
	}
	if a.toll != b.toll {
		return a.toll < b.toll
	}
	return a.next < b.next
}

type frontier []leg

func (q frontier) Len() int           { return len(q) }
func (q frontier) Less(i, j int) bool { return q[i].earlier(q[j]) }
func (q frontier) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *frontier) Push(x any)        { *q = append(*q, x.(leg)) }
func (q *frontier) Pop() any {
	n := len(*q) - 1
	item := (*q)[n]
	*q = (*q)[:n]
	return item
}

// Work backwards from the destination. Transit times are positive, so all
// optimal suffixes are settled before their predecessor. At each terminal
// a tie therefore needs only the first lane ID, never a joined route string.
func (f *Fleet) Path(from, to, kind string) (Route, application.Status) {
	if f.Terminals[from] == nil || f.Terminals[to] == nil {
		return Route{}, application.Missing
	}
	if from == to || !validKind(kind) {
		return Route{}, application.Invalid
	}
	inbound := make(map[string][]string)
	for id, l := range f.Lanes {
		if l.Blocked || kind == "cold" && (f.Terminals[l.Origin].Kind != "cold" || f.Terminals[l.Destination].Kind != "cold") {
			continue
		}
		inbound[l.Destination] = append(inbound[l.Destination], id)
	}
	best := make(map[string]leg)
	q := frontier{{site: to}}
	for q.Len() > 0 {
		p := heap.Pop(&q).(leg)
		if _, done := best[p.site]; done {
			continue
		}
		best[p.site] = p
		if p.site == from {
			route := Route{Days: p.days, Toll: p.toll}
			for site := from; site != to; {
				id := best[site].next
				route.Lanes = append(route.Lanes, id)
				route.Distance += f.Lanes[id].Distance
				site = f.Lanes[id].Destination
			}
			return route, application.OK
		}
		for _, id := range inbound[p.site] {
			l := f.Lanes[id]
			heap.Push(&q, leg{site: l.Origin, next: id, days: p.days + l.Days, toll: p.toll + l.Toll})
		}
	}
	return Route{}, "unreachable"
}
