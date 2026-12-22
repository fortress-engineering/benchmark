package spares

type Move struct {
	Bin, To, Child, Status string
	Units                  int
}

func (n *Network) Transfer(key, source, to string, units, today int) string {
	if code := unused(n.stock.Moves, key); code != "ok" {
		return code
	}
	b, exists := n.stock.Bins[source]
	if !exists {
		return "missing"
	}
	if !b.usable(today) {
		return "blocked"
	}
	dst, exists := n.stock.Depots[to]
	if !exists {
		return "missing"
	}
	if b.Site == to || dst.Paused {
		return "conflict"
	}
	if units < 1 || units > b.free() || units > n.room(to) {
		return "capacity"
	}
	b.OnHand -= units
	n.stock.Bins[source] = b
	n.stock.Moves[key] = Move{Bin: source, To: to, Status: "transit", Units: units}
	return "ok"
}

func (n *Network) Arrive(key, child string) string {
	m, exists := n.stock.Moves[key]
	if !exists {
		return "missing"
	}
	if m.Status != "transit" {
		return "conflict"
	}
	if code := unused(n.stock.Bins, child); code != "ok" {
		return code
	}
	// The origin's quarantine follows the goods at receipt.
	b := n.stock.Bins[m.Bin]
	b.Site, b.OnHand, b.Held = m.To, m.Units, 0
	n.stock.Bins[child] = b
	m.Status, m.Child = "arrived", child
	n.stock.Moves[key] = m
	return "ok"
}

func (n *Network) Divert(key string) string {
	m, exists := n.stock.Moves[key]
	if !exists {
		return "missing"
	}
	if m.Status != "transit" {
		return "conflict"
	}
	b := n.stock.Bins[m.Bin]
	if m.Units > n.room(b.Site) {
		return "capacity"
	}
	b.OnHand += m.Units
	m.Status = "reversed"
	n.stock.Bins[m.Bin], n.stock.Moves[key] = b, m
	return "ok"
}
