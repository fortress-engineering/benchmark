package core

import (
	"orders/internal/trade"
	"sort"
)

// Reachability includes the origin, so one-edge self-cycles are detected.
// Use an explicit work list even when a chain spans the entire journal.
func reachable(edges map[string][]string, origin string) map[string]bool {
	seen := map[string]bool{origin: true}
	queue := []string{origin}
	for i := 0; i < len(queue); i++ {
		for _, next := range edges[queue[i]] {
			if !seen[next] {
				queue = append(queue, next)
				seen[next] = true
			}
		}
	}
	return seen
}

func trace(out Workshop, w trade.Input, d State) string {
	if _, found := d.Bins[w.Ref]; !found {
		return "missing"
	}
	if code := fresh(d.Traces, w.Key); code != "" {
		return code
	}
	descendants := make(map[string][]string)
	for _, m := range d.Moves {
		if m.Status == "arrived" {
			descendants[m.Bin] = append(descendants[m.Bin], m.Child)
		}
	}
	for _, j := range d.Jobs {
		if j.Status == "finished" {
			for _, line := range j.Lines {
				descendants[line.Bin] = append(descendants[line.Bin], j.Output)
			}
		}
	}
	changes := BinChanges{}
	record := trade.Trace{Origin: w.Ref}
	for key := range reachable(descendants, w.Ref) {
		b := d.Bins[key]
		b.Blocked = true
		changes[key] = b
		record.Bins = append(record.Bins, key)
	}
	sort.Strings(record.Bins)
	record.Picks = affectedPicks(d, changes)
	out.RecordTrace(w.Key, record, changes)
	return "ok"
}
