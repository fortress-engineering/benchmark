package entity

import "orders/internal/trade"

type Inventory struct{ stock trade.Logistics }

func (i Inventory) View() trade.Logistics { return i.stock }

func unused[T any](records map[string]T, key string) string {
	if key == "" {
		return "invalid"
	}
	if _, used := records[key]; used {
		return "duplicate"
	}
	return "ok"
}

func record[T any](records *map[string]T, key string, value T) {
	if *records == nil {
		*records = make(map[string]T)
	}
	(*records)[key] = value
}

func (i *Inventory) OpenSite(key string, limit int) string {
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	if code := unused(i.stock.Depots, key); code != "ok" {
		return code
	}
	record(&i.stock.Depots, key, trade.Depot{Limit: limit})
	return "ok"
}

func (i Inventory) Pause(key string, paused bool) string {
	d, ok := i.stock.Depots[key]
	if !ok {
		return "missing"
	}
	if d.Paused == paused {
		return "conflict"
	}
	d.Paused = paused
	i.stock.Depots[key] = d
	return "ok"
}

func (i Inventory) accepting(site string) string {
	d, ok := i.stock.Depots[site]
	if !ok {
		return "missing"
	}
	if d.Paused {
		return "conflict"
	}
	return "ok"
}

// Transit consumes space at the receiving site. Held units are already
// included in physical stock and must only be counted once.
func (i Inventory) room(site string) int {
	space := i.stock.Depots[site].Limit
	for _, bin := range i.stock.Bins {
		if bin.Site == site {
			space -= bin.OnHand
		}
	}
	for _, move := range i.stock.Moves {
		if move.To == site && move.Status == "transit" {
			space -= move.Units
		}
	}
	return space
}

func (i *Inventory) Receive(key, site, sku, batch string, listed bool, units, cost, expiry, today int) string {
	if code := i.accepting(site); code != "ok" {
		return code
	}
	if !listed {
		return "missing"
	}
	if batch == "" {
		return "invalid"
	}
	if code := unused(i.stock.Bins, key); code != "ok" {
		return code
	}
	if units < 1 || units > 1000000 || cost < 1 || cost > 1000000 || expiry <= today || expiry > 365000 {
		return "invalid"
	}
	if units > i.room(site) {
		return "capacity"
	}
	record(&i.stock.Bins, key, trade.Bin{Site: site, SKU: sku, Batch: batch, OnHand: units, Cost: cost, Expires: expiry})
	return "ok"
}

func (i Inventory) Isolate(key string, blocked bool) string {
	bin, ok := i.stock.Bins[key]
	if !ok {
		return "missing"
	}
	if bin.Blocked == blocked {
		return "conflict"
	}
	bin.Blocked = blocked
	i.stock.Bins[key] = bin
	return "ok"
}

func (i *Inventory) Count(key string, units int, actor string, today int) string {
	bin, ok := i.stock.Bins[key]
	if !ok {
		return "missing"
	}
	if bin.Held != 0 {
		return "conflict"
	}
	if units < 0 || units > 1000000 {
		return "invalid"
	}
	if actor == "" {
		return "forbidden"
	}
	if units-bin.OnHand > i.room(bin.Site) {
		return "capacity"
	}
	i.stock.Counts = append(i.stock.Counts, trade.Count{Bin: key, Actor: actor, Before: bin.OnHand, After: units, Day: today})
	bin.OnHand = units
	i.stock.Bins[key] = bin
	return "ok"
}

func usable(bin trade.Bin, today int) bool { return !bin.Blocked && today < bin.Expires }
func free(bin trade.Bin) int               { return bin.OnHand - bin.Held }
