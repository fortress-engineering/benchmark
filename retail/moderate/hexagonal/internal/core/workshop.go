package core

import (
	"orders/internal/trade"
	"sort"
)

type Workshop interface {
	SavePart(string, trade.Part)
	RemovePart(string)
	SaveJob(string, trade.Job, BinChanges)
	RecordTrace(string, trade.Trace, BinChanges)
}

func materials(out Workshop, op string, w trade.Input, d State) string {
	if w.Role != "engineer" || w.Actor == "" {
		return "forbidden"
	}
	if op == "removecomponent" {
		if _, found := d.Parts[w.Key]; !found {
			return "missing"
		}
		out.RemovePart(w.Key)
		return "ok"
	}
	if _, found := d.Products[w.SKU]; !found {
		return "missing"
	}
	if _, found := d.Products[w.Ref]; !found {
		return "missing"
	}
	if w.Units < 1 || w.Units > 100 {
		return "invalid"
	}
	if code := fresh(d.Parts, w.Key); code != "" {
		return code
	}
	dependencies := make(map[string][]string)
	for _, part := range d.Parts {
		if part.SKU == w.SKU && part.Material == w.Ref {
			return "duplicate"
		}
		dependencies[part.SKU] = append(dependencies[part.SKU], part.Material)
	}
	if reachable(dependencies, w.Ref)[w.SKU] {
		return "cycle"
	}
	out.SavePart(w.Key, trade.Part{SKU: w.SKU, Material: w.Ref, Units: w.Units})
	return "ok"
}

func plan(out Workshop, w trade.Input, d State) string {
	if !authorized(d, w.Actor, w.From, "planner") {
		return "forbidden"
	}
	if d.Depots[w.From].Paused {
		return "conflict"
	}
	if code := fresh(d.Jobs, w.Key); code != "" {
		return code
	}
	if _, listed := d.Products[w.SKU]; !listed {
		return "missing"
	}
	if w.Units < 1 || w.Units > 10000 || w.Day < d.Day || w.Day > 365000 {
		return "invalid"
	}
	var parts []trade.Part
	for _, p := range d.Parts {
		if p.SKU == w.SKU {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "incomplete"
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Material < parts[j].Material })
	job := trade.Job{Site: w.From, SKU: w.SKU, Planner: w.Actor, Units: w.Units, Due: w.Day, Status: "scheduled"}
	// Unique direct materials use disjoint bins. Keep reservations local until
	// every material is available, then publish all holds in one call.
	for _, p := range parts {
		lines := selectLines(d, w.From, p.Material, w.Units*p.Units)
		if lines == nil {
			return "capacity"
		}
		job.Lines = append(job.Lines, lines...)
	}
	out.SaveJob(w.Key, job, holdLines(d, job.Lines, true))
	return "ok"
}

func manufacture(out Workshop, op string, w trade.Input, d State) string {
	if op == "plan" {
		return plan(out, w, d)
	}
	j, exists := d.Jobs[w.Key]
	if !exists {
		return "missing"
	}
	if op == "abortjob" {
		if !authorized(d, w.Actor, j.Site, "planner") {
			return "forbidden"
		}
		if j.Status != "scheduled" && j.Status != "running" {
			return "conflict"
		}
		j.Status = "aborted"
		out.SaveJob(w.Key, j, holdLines(d, j.Lines, false))
		return "ok"
	}
	if !authorized(d, w.Actor, j.Site, "foreman") {
		return "forbidden"
	}
	if op == "startjob" {
		if j.Status != "scheduled" {
			return "conflict"
		}
		if j.Planner == w.Actor {
			return "forbidden"
		}
		if d.Day < j.Due {
			return "early"
		}
		if !allUsable(d, j.Lines) {
			return "blocked"
		}
		j.Operator, j.Status = w.Actor, "running"
		out.SaveJob(w.Key, j, nil)
		return "ok"
	}
	if j.Status != "running" {
		return "conflict"
	}
	if j.Operator != w.Actor {
		return "forbidden"
	}
	if code := fresh(d.Bins, w.Ref); code != "" {
		return code
	}
	if !allUsable(d, j.Lines) {
		return "blocked"
	}
	if w.Amount < 0 || w.Amount > 1_000_000 || w.Day <= d.Day {
		return "invalid"
	}
	for _, line := range j.Lines {
		if w.Day > d.Bins[line.Bin].Expires {
			return "invalid"
		}
	}
	changes, inputs := consumeLines(d, j.Lines)
	j.Value = inputs + w.Amount
	cost := (j.Value + j.Units - 1) / j.Units
	if cost > 1_000_000 {
		return "capacity"
	}
	j.Status, j.Output = "finished", w.Ref
	changes[w.Ref] = trade.Bin{Site: j.Site, SKU: j.SKU, Batch: w.Key, OnHand: j.Units, Cost: cost, Expires: w.Day}
	out.SaveJob(w.Key, j, changes)
	return "ok"
}
