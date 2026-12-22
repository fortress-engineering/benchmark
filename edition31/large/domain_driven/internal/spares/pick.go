package spares

type Pick struct {
	Warranty, Site, Status string
	Lines                  []Line
	Value, SentDay         int
}

// Entitlement describes the current replacement obligation at the sales desk.
type Entitlement struct {
	SKU                string
	Units              int
	Approved, Replaced bool
}

func (n *Network) Pick(key, warranty, site string, today int, right Entitlement) string {
	if code := unused(n.stock.Picks, key); code != "ok" {
		return code
	}
	if right.SKU == "" {
		return "missing"
	}
	if !right.Approved {
		return "conflict"
	}
	for _, p := range n.stock.Picks {
		if p.Warranty == warranty && p.Status != "released" {
			return "conflict"
		}
	}
	depot, ok := n.stock.Depots[site]
	if !ok {
		return "missing"
	}
	if depot.Paused {
		return "conflict"
	}
	lines, ok := n.allocate(site, right.SKU, right.Units, today)
	if !ok {
		return "capacity"
	}
	n.hold(lines)
	n.stock.Picks[key] = Pick{Warranty: warranty, Site: site, Status: "held", Lines: lines}
	return "ok"
}

func (n *Network) ReleasePick(key string) string {
	p, ok := n.stock.Picks[key]
	if !ok {
		return "missing"
	}
	if p.Status != "held" {
		return "conflict"
	}
	n.release(p.Lines, false)
	p.Status = "released"
	n.stock.Picks[key] = p
	return "ok"
}

func (n *Network) Dispatch(key string, today int, lookup func(string) Entitlement) string {
	p, ok := n.stock.Picks[key]
	if !ok {
		return "missing"
	}
	if p.Status != "held" || !lookup(p.Warranty).Replaced {
		return "conflict"
	}
	if !n.usable(p.Lines, today) {
		return "blocked"
	}
	n.release(p.Lines, true)
	p.Status, p.SentDay, p.Value = "sent", today, value(p.Lines)
	n.stock.Picks[key] = p
	return "ok"
}
