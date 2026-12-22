package core

import "orders/internal/trade"

type Stockroom interface {
	SetDepot(string, trade.Depot)
	SetBin(string, trade.Bin)
	RecordCount(trade.Count, trade.Bin)
}

// Only changed bins go out through a port. The borrowed view is never edited.
type BinChanges map[string]trade.Bin

func fresh[T any](table map[string]T, key string) string {
	if key == "" {
		return "invalid"
	}
	if _, used := table[key]; used {
		return "duplicate"
	}
	return ""
}

func free(b trade.Bin) int             { return b.OnHand - b.Held }
func usable(b trade.Bin, day int) bool { return !b.Blocked && day < b.Expires }

func room(d State, site string) int {
	left := d.Depots[site].Limit
	for _, b := range d.Bins {
		if b.Site == site {
			left -= b.OnHand
		}
	}
	for _, m := range d.Moves {
		if m.To == site && m.Status == "transit" {
			left -= m.Units
		}
	}
	return left
}

func stockroom(out Stockroom, op string, w trade.Input, d State) string {
	switch op {
	case "depot":
		if w.Limit < 1 || w.Limit > 1_000_000 {
			return "invalid"
		}
		if code := fresh(d.Depots, w.Key); code != "" {
			return code
		}
		out.SetDepot(w.Key, trade.Depot{Limit: w.Limit})
	case "pause":
		site, found := d.Depots[w.Key]
		if !found {
			return "missing"
		}
		if site.Paused == w.Active {
			return "conflict"
		}
		site.Paused = w.Active
		out.SetDepot(w.Key, site)
	case "inbound":
		site, found := d.Depots[w.To]
		if !found {
			return "missing"
		}
		if site.Paused {
			return "conflict"
		}
		if _, listed := d.Products[w.SKU]; !listed {
			return "missing"
		}
		if w.Ref == "" {
			return "invalid"
		}
		if code := fresh(d.Bins, w.Key); code != "" {
			return code
		}
		if w.Units < 1 || w.Units > 1_000_000 || w.Amount < 1 || w.Amount > 1_000_000 || w.Day <= d.Day || w.Day > 365000 {
			return "invalid"
		}
		if room(d, w.To) < w.Units {
			return "capacity"
		}
		out.SetBin(w.Key, trade.Bin{Site: w.To, SKU: w.SKU, Batch: w.Ref, OnHand: w.Units, Cost: w.Amount, Expires: w.Day})
	case "isolate":
		b, found := d.Bins[w.Key]
		if !found {
			return "missing"
		}
		if b.Blocked == w.Active {
			return "conflict"
		}
		b.Blocked = w.Active
		out.SetBin(w.Key, b)
	case "count":
		b, found := d.Bins[w.Key]
		if !found {
			return "missing"
		}
		if b.Held > 0 {
			return "conflict"
		}
		if w.Units < 0 || w.Units > 1_000_000 {
			return "invalid"
		}
		if w.Actor == "" {
			return "forbidden"
		}
		if room(d, b.Site) < w.Units-b.OnHand {
			return "capacity"
		}
		record := trade.Count{Bin: w.Key, Before: b.OnHand, After: w.Units, Actor: w.Actor, Day: d.Day}
		b.OnHand = w.Units
		out.RecordCount(record, b)
	}
	return "ok"
}
