package main

import "network/wire"

type adjustment struct {
	Site, SKU               string
	Before, Reserved, After int
	Reviewer                string
}

func (w *warehouseState) adjust(c wire.Command) wire.Result {
	old, found := w.Adjustments[c.ID]
	if c.Op == "adjustment" {
		if !found {
			return result("missing")
		}
		return row(c.ID, old.Site, old.SKU, old.Before, old.Reserved, old.After, old.Reviewer)
	}
	posting := adjustment{c.Site, c.SKU, c.Amount, c.Tax, c.Units, c.Actor}
	if found {
		if old == posting {
			return result("ok")
		}
		return result("conflict")
	}
	if min(c.Amount, c.Tax, c.Units) < 0 || max(c.Amount, c.Tax, c.Units) > 1000000 {
		return result("invalid")
	}
	site := w.Sites[c.Site]
	if site == nil {
		return result("missing")
	}
	if site.Status != "open" {
		return result("frozen")
	}
	item := site.item(c.SKU)
	if item.Saleable != posting.Before || item.Reserved != posting.Reserved {
		return result("stale")
	}
	if posting.After < item.Reserved {
		return result("shortage")
	}
	occupied := site.Occupied + posting.After - posting.Before
	if occupied > site.Capacity {
		return result("capacity")
	}
	site.Occupied, item.Saleable = occupied, posting.After
	w.Adjustments[c.ID] = posting
	return result("ok")
}
