package spares

type RMA struct{ Pick, Status string }

func (n *Network) AuthorizeReturn(key, pick string, today int) string {
	if code := unused(n.stock.RMAs, key); code != "ok" {
		return code
	}
	p, exists := n.stock.Picks[pick]
	if !exists {
		return "missing"
	}
	if p.Status != "sent" {
		return "conflict"
	}
	for _, r := range n.stock.RMAs {
		if r.Pick == pick {
			return "duplicate"
		}
	}
	if today > p.SentDay+30 {
		return "expired"
	}
	n.stock.RMAs[key] = RMA{pick, "authorized"}
	return "ok"
}

func (n *Network) ReceiveBack(key string) string {
	r, exists := n.stock.RMAs[key]
	if !exists {
		return "missing"
	}
	if r.Status != "authorized" {
		return "conflict"
	}
	p := n.stock.Picks[r.Pick]
	total := 0
	for _, l := range p.Lines {
		total += l.Units
	}
	if total > n.room(p.Site) {
		return "capacity"
	}
	for _, l := range p.Lines {
		b := n.stock.Bins[l.Bin]
		b.OnHand += l.Units
		b.Blocked = true
		n.stock.Bins[l.Bin] = b
	}
	r.Status = "received"
	n.stock.RMAs[key] = r
	return "ok"
}

func (n *Network) Dispose(key string, release bool, today int) string {
	r, exists := n.stock.RMAs[key]
	if !exists {
		return "missing"
	}
	if r.Status != "received" {
		return "conflict"
	}
	lines := n.stock.Picks[r.Pick].Lines
	for _, l := range lines {
		b := n.stock.Bins[l.Bin]
		if release && b.Expires <= today {
			return "expired"
		}
		if !release && b.free() < l.Units {
			return "capacity"
		}
	}
	for _, l := range lines {
		b := n.stock.Bins[l.Bin]
		if release {
			b.Blocked = false
		} else {
			b.OnHand -= l.Units
		}
		n.stock.Bins[l.Bin] = b
	}
	r.Status = "scrapped"
	if release {
		r.Status = "released"
	}
	n.stock.RMAs[key] = r
	return "ok"
}
