package entity

import (
	"orders/internal/trade"
	"sort"
)

func (i *Inventory) AuthorizeReturn(key, ref string, today int) string {
	if code := unused(i.stock.RMAs, key); code != "ok" {
		return code
	}
	pick, ok := i.stock.Picks[ref]
	if !ok {
		return "missing"
	}
	if pick.Status != "sent" {
		return "conflict"
	}
	for _, r := range i.stock.RMAs {
		if r.Pick == ref {
			return "duplicate"
		}
	}
	if today > pick.SentDay+30 {
		return "expired"
	}
	record(&i.stock.RMAs, key, trade.RMA{Pick: ref, Status: "authorized"})
	return "ok"
}

func (i Inventory) Restore(key string) string {
	r, ok := i.stock.RMAs[key]
	if !ok {
		return "missing"
	}
	if r.Status != "authorized" {
		return "conflict"
	}
	p := i.stock.Picks[r.Pick]
	total := 0
	for _, line := range p.Lines {
		total += line.Units
	}
	if total > i.room(p.Site) {
		return "capacity"
	}
	for _, line := range p.Lines {
		bin := i.stock.Bins[line.Bin]
		bin.OnHand += line.Units
		bin.Blocked = true
		i.stock.Bins[line.Bin] = bin
	}
	r.Status = "received"
	i.stock.RMAs[key] = r
	return "ok"
}

func (i Inventory) Dispose(key string, release bool, today int) string {
	r, ok := i.stock.RMAs[key]
	if !ok {
		return "missing"
	}
	if r.Status != "received" {
		return "conflict"
	}
	lines := i.stock.Picks[r.Pick].Lines
	for _, line := range lines {
		bin := i.stock.Bins[line.Bin]
		if release && today >= bin.Expires {
			return "expired"
		}
		if !release && free(bin) < line.Units {
			return "capacity"
		}
	}
	for _, line := range lines {
		bin := i.stock.Bins[line.Bin]
		if release {
			bin.Blocked = false
		} else {
			bin.OnHand -= line.Units
		}
		i.stock.Bins[line.Bin] = bin
	}
	r.Status = "scrapped"
	if release {
		r.Status = "released"
	}
	i.stock.RMAs[key] = r
	return "ok"
}

// Each dispatched pick appears once regardless of how many lines match.
func (i Inventory) quarantine(affected map[string]bool) []string {
	picks := []string{}
	for key, p := range i.stock.Picks {
		if p.Status != "sent" {
			continue
		}
		for _, line := range p.Lines {
			if affected[line.Bin] {
				picks = append(picks, key)
				break
			}
		}
	}
	sort.Strings(picks)
	for key := range affected {
		bin := i.stock.Bins[key]
		bin.Blocked = true
		i.stock.Bins[key] = bin
	}
	return picks
}

func (i *Inventory) Recall(key, batch string) string {
	if code := unused(i.stock.Recalls, key); code != "ok" {
		return code
	}
	affected := map[string]bool{}
	total := 0
	for id, b := range i.stock.Bins {
		if b.Batch == batch {
			affected[id] = true
			total += b.OnHand
		}
	}
	if len(affected) == 0 {
		return "missing"
	}
	record(&i.stock.Recalls, key, trade.Recall{Batch: batch, Units: total, Picks: i.quarantine(affected)})
	return "ok"
}
