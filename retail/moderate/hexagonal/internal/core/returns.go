package core

import (
	"orders/internal/trade"
	"sort"
)

func returns(out Replacements, op string, w trade.Input, d State) string {
	switch op {
	case "recall":
		if code := fresh(d.Recalls, w.Key); code != "" {
			return code
		}
		changes := BinChanges{}
		recall := trade.Recall{Batch: w.Ref}
		for key, b := range d.Bins {
			if b.Batch == w.Ref {
				recall.Units += b.OnHand
				b.Blocked = true
				changes[key] = b
			}
		}
		if len(changes) == 0 {
			return "missing"
		}
		recall.Picks = affectedPicks(d, changes)
		out.RecordRecall(w.Key, recall, changes)
	case "rma":
		if code := fresh(d.RMAs, w.Key); code != "" {
			return code
		}
		p, ok := d.Picks[w.Ref]
		if !ok {
			return "missing"
		}
		if p.Status != "sent" {
			return "conflict"
		}
		for _, previous := range d.RMAs {
			if previous.Pick == w.Ref {
				return "duplicate"
			}
		}
		if d.Day > p.SentDay+30 {
			return "expired"
		}
		out.SaveRMA(w.Key, trade.RMA{Pick: w.Ref, Status: "authorized"}, nil)
	default:
		r, ok := d.RMAs[w.Key]
		if !ok {
			return "missing"
		}
		p := d.Picks[r.Pick]
		changes := BinChanges{}
		if op == "receiveback" {
			if r.Status != "authorized" {
				return "conflict"
			}
			space := room(d, p.Site)
			for _, l := range p.Lines {
				if l.Units > space {
					return "capacity"
				}
				space -= l.Units
				b := d.Bins[l.Bin]
				b.OnHand += l.Units
				b.Blocked = true
				changes[l.Bin] = b
			}
			r.Status = "received"
		} else {
			if r.Status != "received" {
				return "conflict"
			}
			for _, l := range p.Lines {
				b := d.Bins[l.Bin]
				if w.Active {
					if b.Expires <= d.Day {
						return "expired"
					}
					b.Blocked = false
					r.Status = "released"
				} else {
					if free(b) < l.Units {
						return "capacity"
					}
					b.OnHand -= l.Units
					r.Status = "scrapped"
				}
				changes[l.Bin] = b
			}
		}
		out.SaveRMA(w.Key, r, changes)
	}
	return "ok"
}

func affectedPicks(d State, changed BinChanges) []string {
	ids := []string{}
	for key, p := range d.Picks {
		if p.Status != "sent" {
			continue
		}
		for _, l := range p.Lines {
			if _, touched := changed[l.Bin]; touched {
				ids = append(ids, key)
				break
			}
		}
	}
	sort.Strings(ids)
	return ids
}
