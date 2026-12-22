package core

import "orders/internal/trade"

type Treasury interface {
	SaveBatch(string, trade.Batch)
	SaveSnapshot(string, trade.Snapshot)
}

func statementValue(d State, ref string) int {
	r := d.Receipts[d.Statements[ref]]
	return converted(r.Amount, r.Rate)
}

func settlement(out Treasury, op string, w trade.Input, d State) string {
	if op == "batch" {
		if !authorized(d, w.Actor, w.From, "cashier") {
			return "forbidden"
		}
		if code := fresh(d.Batches, w.Key); code != "" {
			return code
		}
		out.SaveBatch(w.Key, trade.Batch{Site: w.From, Clerk: w.Actor, Status: "open", Refs: []string{}})
		return "ok"
	}
	b, found := d.Batches[w.Key]
	if !found {
		return "missing"
	}
	job := "cashier"
	if op == "certify" {
		job = "auditor"
	}
	if !authorized(d, w.Actor, b.Site, job) {
		return "forbidden"
	}
	if b.Status != "open" {
		return "conflict"
	}
	if op == "certify" {
		if w.Actor == b.Clerk {
			return "forbidden"
		}
		if len(b.Refs) == 0 {
			return "incomplete"
		}
		if b.Value != w.Amount {
			return "mismatch"
		}
		b.Status, b.Auditor = "sealed", w.Actor
	} else {
		if w.Actor != b.Clerk {
			return "forbidden"
		}
		// Rebuild the slice even on detach. The existing backing array
		// belongs to the borrowed store view.
		refs := make([]string, 0, len(b.Refs)+1)
		if op == "attach" {
			if _, exists := d.Statements[w.Ref]; !exists {
				return "missing"
			}
			for _, batch := range d.Batches {
				for _, ref := range batch.Refs {
					if ref == w.Ref {
						return "duplicate"
					}
				}
			}
			refs = append(refs, b.Refs...)
			refs = append(refs, w.Ref)
			b.Value += statementValue(d, w.Ref)
		} else {
			for _, ref := range b.Refs {
				if ref != w.Ref {
					refs = append(refs, ref)
				}
			}
			if len(refs) == len(b.Refs) {
				return "missing"
			}
			b.Value -= statementValue(d, w.Ref)
		}
		b.Refs = refs
	}
	out.SaveBatch(w.Key, b)
	return "ok"
}

func audit(out Treasury, w trade.Input, d State) string {
	if !authorized(d, w.Actor, w.From, "auditor") {
		return "forbidden"
	}
	if code := fresh(d.Snapshots, w.Key); code != "" {
		return code
	}
	snapshot := trade.Snapshot{Site: w.From, Day: d.Day}
	for _, b := range d.Bins {
		if b.Site == w.From {
			snapshot.Stock += b.OnHand * b.Cost
		}
	}
	for _, c := range d.Contracts {
		if d.Policies[c.Policy].Site == w.From {
			snapshot.Committed += commitment(c)
		}
	}
	for _, j := range d.Jobs {
		if j.Site == w.From && j.Status == "running" {
			for _, line := range j.Lines {
				snapshot.WIP += line.Cost * line.Units
			}
		}
	}
	for _, b := range d.Batches {
		if b.Site == w.From && b.Status == "exported" {
			snapshot.Exported += b.Value
		}
	}
	for _, m := range d.Messages {
		if d.Batches[m.Batch].Site == w.From && m.Status != "delivered" {
			snapshot.Pending++
		}
	}
	for _, entry := range d.Journal {
		snapshot.Debt += entry.Debtors
	}
	out.SaveSnapshot(w.Key, snapshot)
	return "ok"
}
