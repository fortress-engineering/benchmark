package entity

import (
	"orders/internal/trade"
	"sort"
)

type Workshop struct {
	parts  map[string]trade.Part
	jobs   map[string]trade.Job
	traces map[string]trade.Trace
}

// Walk each reachable node once. Recipes and bin lineage use separate
// graphs, so changing a recipe never changes a finished job's provenance.
type links map[string][]string

func (g links) reachable(origin string) map[string]bool {
	visited := map[string]bool{origin: true}
	queue := []string{origin}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, child := range g[next] {
			if !visited[child] {
				visited[child] = true
				queue = append(queue, child)
			}
		}
	}
	return visited
}

func (w *Workshop) Add(key, sku, material string, units int) string {
	if units < 1 || units > 100 {
		return "invalid"
	}
	if code := unused(w.parts, key); code != "ok" {
		return code
	}
	recipe := links{}
	for _, part := range w.parts {
		if part.SKU == sku && part.Material == material {
			return "duplicate"
		}
		recipe[part.SKU] = append(recipe[part.SKU], part.Material)
	}
	if recipe.reachable(material)[sku] {
		return "cycle"
	}
	record(&w.parts, key, trade.Part{SKU: sku, Material: material, Units: units})
	return "ok"
}

func (w Workshop) Remove(key string) string {
	if _, ok := w.parts[key]; !ok {
		return "missing"
	}
	delete(w.parts, key)
	return "ok"
}

func (w Workshop) directParts(sku string) []trade.Part {
	var parts []trade.Part
	for _, part := range w.parts {
		if part.SKU == sku {
			parts = append(parts, part)
		}
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Material < parts[j].Material })
	return parts
}

func (w *Workshop) Trace(key, origin string, i Inventory) string {
	if _, ok := i.stock.Bins[origin]; !ok {
		return "missing"
	}
	if code := unused(w.traces, key); code != "ok" {
		return code
	}
	children := links{}
	for _, move := range i.stock.Moves {
		if move.Status == "arrived" {
			children[move.Bin] = append(children[move.Bin], move.Child)
		}
	}
	for _, job := range w.jobs {
		if job.Status != "finished" {
			continue
		}
		for _, line := range job.Lines {
			children[line.Bin] = append(children[line.Bin], job.Output)
		}
	}
	found := children.reachable(origin)
	bins := make([]string, 0, len(found))
	for bin := range found {
		bins = append(bins, bin)
	}
	sort.Strings(bins)
	record(&w.traces, key, trade.Trace{Origin: origin, Bins: bins, Picks: i.quarantine(found)})
	return "ok"
}
