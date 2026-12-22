package fleet

import (
	"container/heap"
	"strings"

	"network/wire"
)

// Search backwards from the destination. With strictly positive transit
// times, each suffix is final before its predecessor is visited. Distinct
// alternatives therefore tie-break on the first lane ID alone.
type route struct {
	site, first    string
	days, toll, km int
}

func (r route) better(other route) bool {
	if r.days != other.days {
		return r.days < other.days
	}
	if r.toll != other.toll {
		return r.toll < other.toll
	}
	return r.first < other.first
}

type routes []route

func (q routes) Len() int           { return len(q) }
func (q routes) Less(i, j int) bool { return q[i].better(q[j]) }
func (q routes) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *routes) Push(x any)        { *q = append(*q, x.(route)) }
func (q *routes) Pop() any {
	i := len(*q) - 1
	r := (*q)[i]
	*q = (*q)[:i]
	return r
}

func (f *fleet) path(c wire.Command) wire.Result {
	if f.Terminals[c.Site] == nil || f.Terminals[c.Ref] == nil {
		return result("missing")
	}
	if c.Site == c.Ref || !validKind(c.Kind) {
		return result("invalid")
	}
	inbound := make(map[string][]string)
	for id, l := range f.Lanes {
		if l.Blocked || c.Kind == "cold" && (f.Terminals[l.From].Kind != "cold" || f.Terminals[l.To].Kind != "cold") {
			continue
		}
		inbound[l.To] = append(inbound[l.To], id)
	}
	q := routes{{site: c.Ref}}
	best := map[string]route{c.Ref: q[0]}
	for len(q) > 0 {
		r := heap.Pop(&q).(route)
		if best[r.site] != r {
			continue
		}
		if r.site == c.Site {
			var ids []string
			for site := c.Site; site != c.Ref; {
				id := best[site].first
				ids = append(ids, id)
				site = f.Lanes[id].To
			}
			return row(c.Site, r.days, r.toll, r.km, strings.Join(ids, ","))
		}
		for _, id := range inbound[r.site] {
			l := f.Lanes[id]
			next := route{site: l.From, first: id, days: r.days + l.Days, toll: r.toll + l.Toll, km: r.km + l.Distance}
			if old, ok := best[l.From]; !ok || next.better(old) {
				best[l.From] = next
				heap.Push(&q, next)
			}
		}
	}
	return result("unreachable")
}
