package entity

import "orders/internal/trade"

func (i *Inventory) Transfer(key, source, to string, units, today int) string {
	if code := unused(i.stock.Moves, key); code != "ok" {
		return code
	}
	bin, ok := i.stock.Bins[source]
	if !ok {
		return "missing"
	}
	if !usable(bin, today) {
		return "blocked"
	}
	if code := i.accepting(to); code != "ok" {
		return code
	}
	if to == bin.Site {
		return "conflict"
	}
	if units <= 0 || units > free(bin) || units > i.room(to) {
		return "capacity"
	}
	bin.OnHand -= units
	i.stock.Bins[source] = bin
	record(&i.stock.Moves, key, trade.Move{Bin: source, To: to, Units: units, Status: "transit"})
	return "ok"
}

func (i Inventory) Arrive(key, child string) string {
	move, ok := i.stock.Moves[key]
	if !ok {
		return "missing"
	}
	if move.Status != "transit" {
		return "conflict"
	}
	if code := unused(i.stock.Bins, child); code != "ok" {
		return code
	}
	// Preserve the source's current quarantine, even if imposed in transit.
	bin := i.stock.Bins[move.Bin]
	bin.Site, bin.OnHand, bin.Held = move.To, move.Units, 0
	i.stock.Bins[child] = bin
	move.Status, move.Child = "arrived", child
	i.stock.Moves[key] = move
	return "ok"
}

func (i Inventory) Divert(key string) string {
	move, ok := i.stock.Moves[key]
	if !ok {
		return "missing"
	}
	if move.Status != "transit" {
		return "conflict"
	}
	bin := i.stock.Bins[move.Bin]
	if move.Units > i.room(bin.Site) {
		return "capacity"
	}
	bin.OnHand += move.Units
	i.stock.Bins[move.Bin] = bin
	move.Status = "reversed"
	i.stock.Moves[key] = move
	return "ok"
}
