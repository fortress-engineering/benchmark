package entity

import "orders/internal/trade"

type Office struct {
	Access     Authority
	Purchasing Purchasing
	Workshop   Workshop
	Treasury   Treasury
	snapshots  map[string]trade.Snapshot
}

func (o Office) View() trade.Enterprise {
	return trade.Enterprise{
		Grants: o.Access.grants, Vendors: o.Purchasing.vendors, Contracts: o.Purchasing.contracts,
		Parts: o.Workshop.parts, Jobs: o.Workshop.jobs, Traces: o.Workshop.traces,
		Batches: o.Treasury.batches, Messages: o.Treasury.messages, Snapshots: o.snapshots,
	}
}

// Audit copies scalar values at the cut-off. Debt deliberately spans every
// site while the other figures only describe the requested depot.
func (o *Office) Audit(key, site string, today int, i Inventory, l Ledger) string {
	if code := unused(o.snapshots, key); code != "ok" {
		return code
	}
	s := trade.Snapshot{Site: site, Day: today}
	for _, bin := range i.stock.Bins {
		if bin.Site == site {
			s.Stock += bin.OnHand * bin.Cost
		}
	}
	for _, c := range o.Purchasing.contracts {
		if i.stock.Policies[c.Policy].Site == site {
			s.Committed += committed(c)
		}
	}
	for _, j := range o.Workshop.jobs {
		if j.Site == site && j.Status == "running" {
			s.WIP += costOf(j.Lines)
		}
	}
	for _, b := range o.Treasury.batches {
		if b.Site == site && b.Status == "exported" {
			s.Exported += b.Value
		}
	}
	for _, m := range o.Treasury.messages {
		if m.Status != "delivered" && o.Treasury.batches[m.Batch].Site == site {
			s.Pending++
		}
	}
	for _, e := range l.books.Journal {
		s.Debt += e.Debtors
	}
	record(&o.snapshots, key, s)
	return "ok"
}
