package spares

import (
	"maps"
	"slices"
)

// Workshop and service picks draw from the same inventory. A scheduled
// job retains its actual reservation, independent of later design edits.
type Workshop struct {
	network *Network
	design  Materials
	jobs    map[string]Job
	traces  map[string]Trace
}

type Job struct {
	Site, SKU, Planner, Operator, Output, Status string
	Lines                                        []Line
	Units, Due, Value                            int
}

func (n *Network) Workshop() *Workshop {
	return &Workshop{network: n, design: Materials{make(map[string]Part)}, jobs: make(map[string]Job), traces: make(map[string]Trace)}
}

func (w *Workshop) Design() Materials { return w.design }

func (w *Workshop) Site(key string) (string, bool) {
	j, exists := w.jobs[key]
	return j.Site, exists
}

func (w *Workshop) Snapshot() (map[string]Part, map[string]Job, map[string]Trace) {
	jobs, traces := maps.Clone(w.jobs), maps.Clone(w.traces)
	for k, j := range jobs {
		j.Lines = slices.Clone(j.Lines)
		jobs[k] = j
	}
	for k, t := range traces {
		t.Bins, t.Picks = slices.Clone(t.Bins), slices.Clone(t.Picks)
		traces[k] = t
	}
	return maps.Clone(w.design.parts), jobs, traces
}

func (w *Workshop) Schedule(site, key, sku, planner string, units, due, today int, listed bool) string {
	if w.network.stock.Depots[site].Paused {
		return "conflict"
	}
	if code := unused(w.jobs, key); code != "ok" {
		return code
	}
	if !listed {
		return "missing"
	}
	if units < 1 || units > 10_000 || due < today || due > 365000 {
		return "invalid"
	}
	parts := w.design.direct(sku)
	if len(parts) == 0 {
		return "incomplete"
	}
	var lines []Line
	for _, part := range parts {
		plan, ok := w.network.allocate(site, part.Material, units*part.Units, today)
		if !ok {
			return "capacity"
		}
		lines = append(lines, plan...)
	}
	w.network.hold(lines)
	w.jobs[key] = Job{Site: site, SKU: sku, Planner: planner, Status: "scheduled", Lines: lines, Units: units, Due: due}
	return "ok"
}

func (w *Workshop) Start(key, actor string, today int) string {
	j := w.jobs[key]
	if j.Status != "scheduled" {
		return "conflict"
	}
	if j.Planner == actor {
		return "forbidden"
	}
	if today < j.Due {
		return "early"
	}
	if !w.network.usable(j.Lines, today) {
		return "blocked"
	}
	j.Operator, j.Status = actor, "running"
	w.jobs[key] = j
	return "ok"
}

func (w *Workshop) Abort(key string) string {
	j := w.jobs[key]
	if j.Status != "scheduled" && j.Status != "running" {
		return "conflict"
	}
	w.network.release(j.Lines, false)
	j.Status = "aborted"
	w.jobs[key] = j
	return "ok"
}

func (w *Workshop) Complete(key, actor, output string, overhead, expiry, today int) string {
	j := w.jobs[key]
	if j.Status != "running" {
		return "conflict"
	}
	if j.Operator != actor {
		return "forbidden"
	}
	bins := w.network.stock.Bins
	if code := unused(bins, output); code != "ok" {
		return code
	}
	if !w.network.usable(j.Lines, today) {
		return "blocked"
	}
	if overhead < 0 || overhead > 1_000_000 || expiry <= today {
		return "invalid"
	}
	for _, l := range j.Lines {
		if expiry > bins[l.Bin].Expires {
			return "invalid"
		}
	}
	j.Value = value(j.Lines) + overhead
	cost := (j.Value + j.Units - 1) / j.Units
	if cost > 1_000_000 {
		return "capacity"
	}
	w.network.release(j.Lines, true)
	bins[output] = Bin{Site: j.Site, SKU: j.SKU, Batch: key, OnHand: j.Units, Cost: cost, Expires: expiry}
	j.Output, j.Status = output, "finished"
	w.jobs[key] = j
	return "ok"
}

func (w *Workshop) InProgress(site string) int {
	total := 0
	for _, j := range w.jobs {
		if j.Site == site && j.Status == "running" {
			total += value(j.Lines)
		}
	}
	return total
}
