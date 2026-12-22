package spares

import "sort"

type Recall struct {
	Batch string
	Picks []string
	Units int
}

func (n *Network) affected(bins map[string]bool) []string {
	picks := []string{}
	for key, p := range n.stock.Picks {
		if p.Status != "sent" {
			continue
		}
		for _, l := range p.Lines {
			if bins[l.Bin] {
				picks = append(picks, key)
				break
			}
		}
	}
	sort.Strings(picks)
	return picks
}

func (n *Network) quarantine(bins map[string]bool) {
	for key := range bins {
		b := n.stock.Bins[key]
		b.Blocked = true
		n.stock.Bins[key] = b
	}
}

func (n *Network) Recall(key, batch string) string {
	if code := unused(n.stock.Recalls, key); code != "ok" {
		return code
	}
	bins := map[string]bool{}
	units := 0
	for id, b := range n.stock.Bins {
		if b.Batch == batch {
			bins[id] = true
			units += b.OnHand
		}
	}
	if len(bins) == 0 {
		return "missing"
	}
	n.quarantine(bins)
	n.stock.Recalls[key] = Recall{batch, n.affected(bins), units}
	return "ok"
}
