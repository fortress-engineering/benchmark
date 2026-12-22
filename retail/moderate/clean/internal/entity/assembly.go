package entity

import "orders/internal/trade"

func (w *Workshop) Plan(key, site, sku, actor string, listed bool, units, due, today int, i Inventory) string {
	if code := i.accepting(site); code != "ok" {
		return code
	}
	if code := unused(w.jobs, key); code != "ok" {
		return code
	}
	if !listed {
		return "missing"
	}
	if units < 1 || units > 10000 || due < today || due > 365000 {
		return "invalid"
	}
	parts := w.directParts(sku)
	if len(parts) == 0 {
		return "incomplete"
	}

	// Each direct material occurs once. Selections for distinct materials
	// cannot draw from the same bin and can be committed together.
	var lines []trade.Line
	for _, part := range parts {
		selected := i.selectLines(site, part.Material, units*part.Units, today)
		if selected == nil {
			return "capacity"
		}
		lines = append(lines, selected...)
	}
	i.hold(lines)
	record(&w.jobs, key, trade.Job{Site: site, SKU: sku, Planner: actor, Units: units, Due: due, Lines: lines, Status: "scheduled"})
	return "ok"
}

func (w Workshop) Start(key, actor string, today int, i Inventory) string {
	job := w.jobs[key]
	if job.Status != "scheduled" {
		return "conflict"
	}
	if job.Planner == actor {
		return "forbidden"
	}
	if today < job.Due {
		return "early"
	}
	if !i.ready(job.Lines, today) {
		return "blocked"
	}
	job.Operator, job.Status = actor, "running"
	w.jobs[key] = job
	return "ok"
}

func (w Workshop) Abort(key string, i Inventory) string {
	job := w.jobs[key]
	if job.Status != "scheduled" && job.Status != "running" {
		return "conflict"
	}
	i.clearHold(job.Lines, false)
	job.Status = "aborted"
	w.jobs[key] = job
	return "ok"
}

func (w Workshop) Complete(key, actor, output string, overhead, expiry, today int, i Inventory) string {
	job := w.jobs[key]
	if job.Status != "running" {
		return "conflict"
	}
	if job.Operator != actor {
		return "forbidden"
	}
	if code := unused(i.stock.Bins, output); code != "ok" {
		return code
	}
	if !i.ready(job.Lines, today) {
		return "blocked"
	}
	if overhead < 0 || overhead > 1000000 || expiry <= today {
		return "invalid"
	}
	for _, line := range job.Lines {
		if expiry > i.stock.Bins[line.Bin].Expires {
			return "invalid"
		}
	}
	total := costOf(job.Lines) + overhead
	unitCost := (total + job.Units - 1) / job.Units
	if unitCost > 1000000 {
		return "capacity"
	}

	// Every finished unit consumes at least one input at the same site.
	i.clearHold(job.Lines, true)
	i.stock.Bins[output] = trade.Bin{Site: job.Site, SKU: job.SKU, Batch: key, OnHand: job.Units, Cost: unitCost, Expires: expiry}
	job.Output, job.Value, job.Status = output, total, "finished"
	w.jobs[key] = job
	return "ok"
}
