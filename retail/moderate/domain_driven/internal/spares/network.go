// Package spares manages a service inventory separate from retail stock.
// Bin reservations and inbound transfers compete for physical capacity
// within a single network.
package spares

import (
	"maps"
	"slices"
)

type Network struct{ stock Inventory }
type Inventory struct {
	Depots    map[string]Depot
	Bins      map[string]Bin
	Counts    []Count
	Moves     map[string]Move
	Picks     map[string]Pick
	RMAs      map[string]RMA
	Recalls   map[string]Recall
	Policies  map[string]Policy
	Forecasts map[string]Forecast
}

func Open() *Network {
	return &Network{stock: Inventory{
		Depots: make(map[string]Depot), Bins: make(map[string]Bin),
		Moves: make(map[string]Move), Picks: make(map[string]Pick),
		RMAs: make(map[string]RMA), Recalls: make(map[string]Recall),
		Policies: make(map[string]Policy), Forecasts: make(map[string]Forecast),
	}}
}

func (n *Network) Snapshot() Inventory {
	s := n.stock
	s.Depots, s.Bins = maps.Clone(s.Depots), maps.Clone(s.Bins)
	s.Counts, s.Moves = slices.Clone(s.Counts), maps.Clone(s.Moves)
	s.Picks, s.RMAs, s.Recalls = maps.Clone(s.Picks), maps.Clone(s.RMAs), maps.Clone(s.Recalls)
	for key, p := range s.Picks {
		p.Lines = slices.Clone(p.Lines)
		s.Picks[key] = p
	}
	for key, r := range s.Recalls {
		r.Picks = slices.Clone(r.Picks)
		s.Recalls[key] = r
	}
	s.Policies, s.Forecasts = maps.Clone(s.Policies), maps.Clone(s.Forecasts)
	return s
}

func unused[T any](items map[string]T, key string) string {
	if key == "" {
		return "invalid"
	}
	if _, exists := items[key]; exists {
		return "duplicate"
	}
	return "ok"
}

type Depot struct {
	Limit  int
	Paused bool
}
type Bin struct {
	Site, SKU, Batch            string
	OnHand, Held, Cost, Expires int
	Blocked                     bool
}
type Count struct {
	Bin, Actor         string
	Before, After, Day int
}

func (b Bin) usable(today int) bool { return !b.Blocked && today < b.Expires }
func (b Bin) free() int             { return b.OnHand - b.Held }

func (n *Network) room(site string) int {
	space := n.stock.Depots[site].Limit
	for _, b := range n.stock.Bins {
		if b.Site == site {
			space -= b.OnHand
		}
	}
	for _, m := range n.stock.Moves {
		if m.To == site && m.Status == "transit" {
			space -= m.Units
		}
	}
	return space
}

func (n *Network) Establish(site string, limit int) string {
	if site == "" || limit < 1 || limit > 1_000_000 {
		return "invalid"
	}
	if _, exists := n.stock.Depots[site]; exists {
		return "duplicate"
	}
	n.stock.Depots[site] = Depot{Limit: limit}
	return "ok"
}

func (n *Network) Pause(site string, on bool) string {
	d, exists := n.stock.Depots[site]
	if !exists {
		return "missing"
	}
	if d.Paused == on {
		return "conflict"
	}
	d.Paused = on
	n.stock.Depots[site] = d
	return "ok"
}

func (n *Network) Inbound(site, key, sku, batch string, units, cost, expiry, today int, listed bool) string {
	d, exists := n.stock.Depots[site]
	if !exists {
		return "missing"
	}
	if d.Paused {
		return "conflict"
	}
	if !listed {
		return "missing"
	}
	if batch == "" {
		return "invalid"
	}
	if code := unused(n.stock.Bins, key); code != "ok" {
		return code
	}
	if units < 1 || units > 1_000_000 || cost < 1 || cost > 1_000_000 || expiry <= today || expiry > 365000 {
		return "invalid"
	}
	if units > n.room(site) {
		return "capacity"
	}
	n.stock.Bins[key] = Bin{Site: site, SKU: sku, Batch: batch, OnHand: units, Cost: cost, Expires: expiry}
	return "ok"
}

func (n *Network) Isolate(key string, on bool) string {
	b, exists := n.stock.Bins[key]
	if !exists {
		return "missing"
	}
	if b.Blocked == on {
		return "conflict"
	}
	b.Blocked = on
	n.stock.Bins[key] = b
	return "ok"
}

func (n *Network) Count(key, actor string, units, today int) string {
	b, exists := n.stock.Bins[key]
	if !exists {
		return "missing"
	}
	if b.Held != 0 {
		return "conflict"
	}
	if units < 0 || units > 1_000_000 {
		return "invalid"
	}
	if actor == "" {
		return "forbidden"
	}
	if units-b.OnHand > n.room(b.Site) {
		return "capacity"
	}
	n.stock.Counts = append(n.stock.Counts, Count{key, actor, b.OnHand, units, today})
	b.OnHand = units
	n.stock.Bins[key] = b
	return "ok"
}
