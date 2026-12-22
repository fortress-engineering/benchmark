package entity

import (
	"orders/internal/trade"
	"sort"
)

// Select without touching inventory. The caller may need to validate
// further materials before reserving any of the returned quantities.
func (i Inventory) selectLines(site, sku string, units, today int) []trade.Line {
	bins := i.stock.Bins
	var keys []string
	for key, b := range bins {
		if b.Site == site && b.SKU == sku && usable(b, today) && free(b) > 0 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(a, b int) bool {
		x, y := keys[a], keys[b]
		if bins[x].Expires == bins[y].Expires {
			return x < y
		}
		return bins[x].Expires < bins[y].Expires
	})
	var lines []trade.Line
	for _, key := range keys {
		bin := bins[key]
		take := min(units, free(bin))
		lines = append(lines, trade.Line{Bin: key, Units: take, Cost: bin.Cost})
		units -= take
		if units == 0 {
			return lines
		}
	}
	return nil
}

func (i Inventory) hold(lines []trade.Line) {
	for _, line := range lines {
		bin := i.stock.Bins[line.Bin]
		bin.Held += line.Units
		i.stock.Bins[line.Bin] = bin
	}
}

func (i Inventory) clearHold(lines []trade.Line, consume bool) {
	for _, line := range lines {
		bin := i.stock.Bins[line.Bin]
		bin.Held -= line.Units
		if consume {
			bin.OnHand -= line.Units
		}
		i.stock.Bins[line.Bin] = bin
	}
}

func (i Inventory) ready(lines []trade.Line, today int) bool {
	for _, line := range lines {
		if !usable(i.stock.Bins[line.Bin], today) {
			return false
		}
	}
	return true
}

func costOf(lines []trade.Line) int {
	total := 0
	for _, line := range lines {
		total += line.Cost * line.Units
	}
	return total
}

func (i *Inventory) Pick(key, ref, site string, w trade.Warranty, sale Sale, today int) string {
	if code := unused(i.stock.Picks, key); code != "ok" {
		return code
	}
	if w.Order == "" {
		return "missing"
	}
	if w.Status != "approved" || sale.Phase != "shipped" {
		return "conflict"
	}
	for _, p := range i.stock.Picks {
		if p.Warranty == ref && p.Status != "released" {
			return "conflict"
		}
	}
	if code := i.accepting(site); code != "ok" {
		return code
	}
	lines := i.selectLines(site, sale.Item, w.Units, today)
	if lines == nil {
		return "capacity"
	}
	i.hold(lines)
	record(&i.stock.Picks, key, trade.Pick{Warranty: ref, Site: site, Status: "held", Lines: lines})
	return "ok"
}

func (i Inventory) Release(key string) string {
	p, ok := i.stock.Picks[key]
	if !ok {
		return "missing"
	}
	if p.Status != "held" {
		return "conflict"
	}
	i.clearHold(p.Lines, false)
	p.Status = "released"
	i.stock.Picks[key] = p
	return "ok"
}

func (i Inventory) Send(key string, w trade.Warranty, sale Sale, today int) string {
	p, ok := i.stock.Picks[key]
	if !ok {
		return "missing"
	}
	if p.Status != "held" || w.Status != "replaced" || sale.Phase != "shipped" {
		return "conflict"
	}
	if !i.ready(p.Lines, today) {
		return "blocked"
	}
	i.clearHold(p.Lines, true)
	p.Status, p.Value, p.SentDay = "sent", costOf(p.Lines), today
	i.stock.Picks[key] = p
	return "ok"
}
