package core

import (
	"orders/internal/trade"
	"sort"
)

type Replacements interface {
	SavePick(string, trade.Pick, BinChanges)
	SaveRMA(string, trade.RMA, BinChanges)
	RecordRecall(string, trade.Recall, BinChanges)
}

// Select earliest expiry first. Equal expiries use the exact bin key.
// Commit holds only once the entire request has been planned.
func selectLines(d State, site, sku string, units int) []trade.Line {
	var keys []string
	for key, b := range d.Bins {
		if b.Site == site && b.SKU == sku && usable(b, d.Day) && free(b) > 0 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		x, y := d.Bins[keys[i]].Expires, d.Bins[keys[j]].Expires
		if x == y {
			return keys[i] < keys[j]
		}
		return x < y
	})
	var lines []trade.Line
	for _, key := range keys {
		b := d.Bins[key]
		take := min(units, free(b))
		lines = append(lines, trade.Line{Bin: key, Units: take, Cost: b.Cost})
		units -= take
		if units == 0 {
			return lines
		}
	}
	return nil
}

func allUsable(d State, lines []trade.Line) bool {
	for _, l := range lines {
		if !usable(d.Bins[l.Bin], d.Day) {
			return false
		}
	}
	return true
}

func holdLines(d State, lines []trade.Line, reserve bool) BinChanges {
	changes := BinChanges{}
	for _, l := range lines {
		b := d.Bins[l.Bin]
		if reserve {
			b.Held += l.Units
		} else {
			b.Held -= l.Units
		}
		changes[l.Bin] = b
	}
	return changes
}

func consumeLines(d State, lines []trade.Line) (BinChanges, int) {
	changes := holdLines(d, lines, false)
	value := 0
	for _, l := range lines {
		b := changes[l.Bin]
		b.OnHand -= l.Units
		changes[l.Bin] = b
		value += l.Units * l.Cost
	}
	return changes, value
}

func picking(out Replacements, op string, w trade.Input, d State) string {
	if op == "pick" {
		if code := fresh(d.Picks, w.Key); code != "" {
			return code
		}
		auth, found := d.Warranties[w.Ref]
		if !found {
			return "missing"
		}
		order := d.Orders[auth.Order]
		if auth.Status != "approved" || order.Status != "shipped" {
			return "conflict"
		}
		for _, p := range d.Picks {
			if p.Warranty == w.Ref && (p.Status == "held" || p.Status == "sent") {
				return "conflict"
			}
		}
		site, found := d.Depots[w.From]
		if !found {
			return "missing"
		}
		if site.Paused {
			return "conflict"
		}
		lines := selectLines(d, w.From, order.SKU, auth.Units)
		if lines == nil {
			return "capacity"
		}
		p := trade.Pick{Warranty: w.Ref, Site: w.From, Lines: lines, Status: "held"}
		out.SavePick(w.Key, p, holdLines(d, lines, true))
		return "ok"
	}
	p, found := d.Picks[w.Key]
	if !found {
		return "missing"
	}
	if p.Status != "held" {
		return "conflict"
	}
	if op == "releasepick" {
		p.Status = "released"
		out.SavePick(w.Key, p, holdLines(d, p.Lines, false))
	} else {
		auth := d.Warranties[p.Warranty]
		if auth.Status != "replaced" || d.Orders[auth.Order].Status != "shipped" {
			return "conflict"
		}
		if !allUsable(d, p.Lines) {
			return "blocked"
		}
		changes, value := consumeLines(d, p.Lines)
		p.Status, p.Value, p.SentDay = "sent", value, d.Day
		out.SavePick(w.Key, p, changes)
	}
	return "ok"
}
