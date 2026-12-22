package core

import "orders/internal/trade"

// A movement changes one bin, at origin for departure or reversal,
// and at destination for arrival.
type Transfers interface {
	MoveStock(key string, m trade.Move, bin string, b trade.Bin)
}

func transfer(out Transfers, op string, w trade.Input, d State) string {
	if op == "move" {
		if code := fresh(d.Moves, w.Key); code != "" {
			return code
		}
		b, found := d.Bins[w.Ref]
		if !found {
			return "missing"
		}
		if !usable(b, d.Day) {
			return "blocked"
		}
		site, found := d.Depots[w.To]
		if !found {
			return "missing"
		}
		if w.To == b.Site || site.Paused {
			return "conflict"
		}
		if w.Units < 1 || w.Units > free(b) || room(d, w.To) < w.Units {
			return "capacity"
		}
		b.OnHand -= w.Units
		m := trade.Move{Bin: w.Ref, To: w.To, Units: w.Units, Status: "transit"}
		out.MoveStock(w.Key, m, w.Ref, b)
		return "ok"
	}
	m, found := d.Moves[w.Key]
	if !found {
		return "missing"
	}
	if m.Status != "transit" {
		return "conflict"
	}
	b := d.Bins[m.Bin]
	if op == "arrive" {
		if code := fresh(d.Bins, w.Ref); code != "" {
			return code
		}
		m.Status, m.Child = "arrived", w.Ref
		b.Site, b.OnHand, b.Held = m.To, m.Units, 0
		out.MoveStock(w.Key, m, w.Ref, b)
	} else {
		if room(d, b.Site) < m.Units {
			return "capacity"
		}
		m.Status = "reversed"
		b.OnHand += m.Units
		out.MoveStock(w.Key, m, m.Bin, b)
	}
	return "ok"
}
