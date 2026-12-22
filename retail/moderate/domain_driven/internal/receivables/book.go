// Package receivables owns the service ledger. Each document change
// and its posting share the same Book consistency boundary.
package receivables

import (
	"maps"
	"slices"
)

type Book struct{ records Records }

type Records struct {
	Terms         map[string]Agreement
	Rates         map[string]int
	Offers        map[string]Quote
	Invoices      map[string]Invoice
	Receipts      map[string]Receipt
	Allocations   map[string]Allocation
	Statements    map[string]string
	Journal       []Posting
	ClosedThrough int
}

func Open() *Book {
	return &Book{records: Records{
		Terms: make(map[string]Agreement), Rates: make(map[string]int),
		Offers: make(map[string]Quote), Invoices: make(map[string]Invoice),
		Receipts: make(map[string]Receipt), Allocations: make(map[string]Allocation),
		Statements: make(map[string]string),
	}}
}

func (b *Book) Snapshot() Records {
	r := b.records
	r.Terms, r.Rates = maps.Clone(r.Terms), maps.Clone(r.Rates)
	r.Offers, r.Invoices = maps.Clone(r.Offers), maps.Clone(r.Invoices)
	r.Receipts, r.Allocations = maps.Clone(r.Receipts), maps.Clone(r.Allocations)
	r.Statements, r.Journal = maps.Clone(r.Statements), slices.Clone(r.Journal)
	return r
}

type Posting struct {
	Action, Key                                        string
	Day, Debtors, Bank, Holding, Income, Tax, FX, Loss int
}

func (b *Book) post(p Posting) {
	if p.Debtors+p.Bank+p.Holding+p.Income+p.Tax+p.FX+p.Loss != 0 {
		panic("unbalanced service posting")
	}
	b.records.Journal = append(b.records.Journal, p)
}

func (b *Book) Reconcile(key, receipt string, amount int) string {
	if key == "" {
		return "invalid"
	}
	if _, found := b.records.Statements[key]; found {
		return "duplicate"
	}
	r, found := b.records.Receipts[receipt]
	if !found {
		return "missing"
	}
	for _, assigned := range b.records.Statements {
		if assigned == receipt {
			return "conflict"
		}
	}
	if amount != convert(r.Amount, r.Rate) {
		return "mismatch"
	}
	b.records.Statements[key] = receipt
	return "ok"
}

func (b *Book) Close(day, today int) string {
	if day <= b.records.ClosedThrough || day > today+1 {
		return "invalid"
	}
	// Statement assignments are injective and never removed.
	if len(b.records.Statements) != len(b.records.Receipts) {
		return "unmatched"
	}
	for _, invoice := range b.records.Invoices {
		if invoice.Disputed {
			return "conflict"
		}
	}
	b.records.ClosedThrough = day
	return "ok"
}
