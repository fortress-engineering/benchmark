package depots

import (
	"container/heap"
	"network/decision"
)

type fare struct{ Days, Toll int }

func (f fare) plus(l *Lane) fare  { return fare{f.Days + l.Days, f.Toll + l.Toll} }
func (f fare) better(g fare) bool { return f.Days < g.Days || (f.Days == g.Days && f.Toll < g.Toll) }

type stop struct {
	site string
	cost fare
}
type frontier []stop

func (q frontier) Len() int           { return len(q) }
func (q frontier) Less(i, j int) bool { return q[i].cost.better(q[j].cost) }
func (q frontier) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *frontier) Push(v any)        { *q = append(*q, v.(stop)) }
func (q *frontier) Pop() any          { i := len(*q) - 1; v := (*q)[i]; *q = (*q)[:i]; return v }

type Route struct {
	Days, Toll, KM int
	Lanes          []string
}

// Price suffixes backwards. Positive transit times ensure every optimal
// next stop has already been settled when the origin leaves the queue.
func (n Network) Path(from, to, kind string) (Route, decision.Code) {
	if n.Terminals[from] == nil || n.Terminals[to] == nil {
		return Route{}, decision.Missing
	}
	if from == to || (kind != "dry" && kind != "cold") {
		return Route{}, decision.Invalid
	}
	inbound := map[string][]string{}
	for id, l := range n.Lanes {
		if l.Blocked || (kind == "cold" && (n.Terminals[l.From].Kind != "cold" || n.Terminals[l.To].Kind != "cold")) {
			continue
		}
		inbound[l.To] = append(inbound[l.To], id)
	}
	best := map[string]fare{to: {}}
	next := map[string]string{}
	q := frontier{{site: to}}
	for q.Len() > 0 {
		s := heap.Pop(&q).(stop)
		if best[s.site] != s.cost {
			continue
		}
		if s.site == from {
			break
		}
		for _, id := range inbound[s.site] {
			l := n.Lanes[id]
			offer := s.cost.plus(l)
			prior, found := best[l.From]
			if !found || offer.better(prior) {
				best[l.From] = offer
				next[l.From] = id
				heap.Push(&q, stop{l.From, offer})
			} else if offer == prior && id < next[l.From] {
				// Globally unique lane IDs resolve the first differing step.
				next[l.From] = id
			}
		}
	}
	price, ok := best[from]
	if !ok {
		return Route{}, "unreachable"
	}
	r := Route{Days: price.Days, Toll: price.Toll}
	for from != to {
		id := next[from]
		l := n.Lanes[id]
		r.Lanes = append(r.Lanes, id)
		r.KM += l.KM
		from = l.To
	}
	return r, decision.OK
}
