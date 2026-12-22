package core

import "orders/internal/trade"

type Collections interface {
	SaveInvoice(key string, invoice trade.Invoice)
	SaveStatement(key, receipt string)
	CloseThrough(day int)
}

func followUp(out Collections, op string, w trade.Input, d State) string {
	inv, exists := d.Invoices[w.Key]
	if !exists {
		return "missing"
	}
	if inv.Open == 0 {
		return "conflict"
	}
	if op == "dispute" {
		if inv.Disputed == w.Active {
			return "conflict"
		}
		inv.Disputed = w.Active
	} else {
		if inv.Disputed {
			return "conflict"
		}
		if d.Day <= inv.Due {
			return "early"
		}
		if inv.Last == d.Day {
			return "duplicate"
		}
		inv.Last = d.Day
		inv.Notices++
	}
	out.SaveInvoice(w.Key, inv)
	return "ok"
}

func reconcile(out Collections, op string, w trade.Input, d State) string {
	if op == "statement" {
		if w.Key == "" {
			return "invalid"
		}
		if _, exists := d.Statements[w.Key]; exists {
			return "duplicate"
		}
		receipt, ok := d.Receipts[w.Ref]
		if !ok {
			return "missing"
		}
		for _, id := range d.Statements {
			if id == w.Ref {
				return "conflict"
			}
		}
		if w.Amount != converted(receipt.Amount, receipt.Rate) {
			return "mismatch"
		}
		out.SaveStatement(w.Key, w.Ref)
	} else {
		if w.Day <= d.ClosedThrough || w.Day > d.Day+1 {
			return "invalid"
		}
		// A statement is bound once to one existing receipt.
		if len(d.Statements) != len(d.Receipts) {
			return "unmatched"
		}
		for _, inv := range d.Invoices {
			if inv.Disputed {
				return "conflict"
			}
		}
		out.CloseThrough(w.Day)
	}
	return "ok"
}
