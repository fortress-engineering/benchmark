package main

import (
	"network/decision"
	"network/inventory"
	"network/wire"
)

func warehouse(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	w := inventory.New()
	restore(previous, &w)
	return commit(previous, &w, handleWarehouse(w, c))
}

func handleWarehouse(w inventory.Custody, c wire.Command) wire.Result {
	load := inventory.Delivery{Site: c.Site, SKU: c.SKU, Units: c.Units}
	switch c.Op {
	case "site":
		return answer(w.Open(c.ID, c.Units))
	case "restrict":
		return answer(w.Sites[c.ID].Restrict(c.Kind))
	case "receive":
		return answer(w.Receive(c.ID, load))
	case "dock":
		return answer(w.Dock(c.ID, inventory.ReturnLoad{Order: c.Ref, Delivery: load}))
	case "inspect":
		return answer(w.Inspect(c.ID, c.Kind, c.Actor))
	case "reserve":
		return answer(w.Reserve(c.ID, load))
	case "cancel", "dispatch":
		return answer(w.Finish(c.ID, c.Op == "dispatch"))
	case "move":
		return answer(w.Move(load, c.Ref))
	case "adjust":
		return answer(w.Adjust(c.ID, inventory.Adjustment{Site: c.Site, SKU: c.SKU, Before: c.Amount, Reserved: c.Tax, After: c.Units, Supervisor: c.Actor}))
	case "adjustment":
		a, ok := w.Adjustments[c.ID]
		if !ok {
			return answer(decision.Missing)
		}
		return row(c.ID, "%s:%s:%d:%d:%d:%s", a.Site, a.SKU, a.Before, a.Reserved, a.After, a.Supervisor)
	case "stock":
		f := w.Sites[c.Site]
		if f == nil {
			return answer(decision.Missing)
		}
		s := f.Stock[c.SKU]
		return row(c.SKU, "%d:%d:%d:%d:%d:%s", s.Saleable, s.Reserved, s.Quarantine, s.Scrapped, f.Space(), f.Status)
	case "receipt":
		r := w.Receipts[c.ID]
		if r == nil {
			return answer(decision.Missing)
		}
		return row(c.ID, "%s:%s:%s:%d:%s:%s", r.Order, r.Site, r.SKU, r.Units, r.Status, optional(r.Inspector))
	case "reservation":
		r := w.Reservations[c.ID]
		if r == nil {
			return answer(decision.Missing)
		}
		return row(c.ID, "%s:%s:%d:%s", r.Site, r.SKU, r.Units, r.Status)
	}
	return answer(decision.Unknown)
}
