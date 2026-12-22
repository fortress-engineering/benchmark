package spares

import "sort"

type Line struct {
	Bin         string
	Units, Cost int
}

// Allocate by earliest expiry and then bin key. Planning is read-only so
// several materials can be planned together before placing any holds.
func (n *Network) allocate(site, sku string, units, today int) ([]Line, bool) {
	var bins []string
	for key, b := range n.stock.Bins {
		if b.Site == site && b.SKU == sku && b.usable(today) && b.free() > 0 {
			bins = append(bins, key)
		}
	}
	sort.Slice(bins, func(i, j int) bool {
		a, b := n.stock.Bins[bins[i]], n.stock.Bins[bins[j]]
		if a.Expires == b.Expires {
			return bins[i] < bins[j]
		}
		return a.Expires < b.Expires
	})
	var lines []Line
	for _, key := range bins {
		b := n.stock.Bins[key]
		take := min(units, b.free())
		lines = append(lines, Line{key, take, b.Cost})
		units -= take
		if units == 0 {
			return lines, true
		}
	}
	return nil, false
}

func (n *Network) hold(lines []Line) {
	for _, line := range lines {
		b := n.stock.Bins[line.Bin]
		b.Held += line.Units
		n.stock.Bins[line.Bin] = b
	}
}

func (n *Network) usable(lines []Line, today int) bool {
	for _, l := range lines {
		if !n.stock.Bins[l.Bin].usable(today) {
			return false
		}
	}
	return true
}

func (n *Network) release(lines []Line, consume bool) {
	for _, line := range lines {
		b := n.stock.Bins[line.Bin]
		b.Held -= line.Units
		if consume {
			b.OnHand -= line.Units
		}
		n.stock.Bins[line.Bin] = b
	}
}

func value(lines []Line) int {
	total := 0
	for _, l := range lines {
		total += l.Units * l.Cost
	}
	return total
}
