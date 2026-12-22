package spares

import "sort"

type Trace struct {
	Origin      string
	Bins, Picks []string
}

func (w *Workshop) Trace(key, origin string) string {
	n := w.network
	if _, found := n.stock.Bins[origin]; !found {
		return "missing"
	}
	if code := unused(w.traces, key); code != "ok" {
		return code
	}
	graph := make(map[string][]string)
	for _, m := range n.stock.Moves {
		if m.Status == "arrived" {
			graph[m.Bin] = append(graph[m.Bin], m.Child)
		}
	}
	for _, j := range w.jobs {
		if j.Status != "finished" {
			continue
		}
		for _, line := range j.Lines {
			graph[line.Bin] = append(graph[line.Bin], j.Output)
		}
	}
	reached := descendants(graph, origin)
	bins := make([]string, 0, len(reached))
	for bin := range reached {
		bins = append(bins, bin)
	}
	sort.Strings(bins)
	n.quarantine(reached)
	w.traces[key] = Trace{origin, bins, n.affected(reached)}
	return "ok"
}
