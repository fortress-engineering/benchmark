package entity

import (
	"orders/internal/trade"
	"slices"
)

type Treasury struct {
	batches  map[string]trade.Batch
	messages map[string]trade.Message
}

func (t *Treasury) Open(key, site, actor string) string {
	if code := unused(t.batches, key); code != "ok" {
		return code
	}
	record(&t.batches, key, trade.Batch{Site: site, Clerk: actor, Status: "open", Refs: []string{}})
	return "ok"
}

func (l Ledger) statementValue(ref string) (int, bool) {
	id, found := l.books.Statements[ref]
	if !found {
		return 0, false
	}
	payment := l.books.Receipts[id]
	return baseValue(payment.Amount, payment.Rate), true
}

func (t Treasury) Change(key, actor, ref string, attach bool, l Ledger) string {
	b := t.batches[key]
	if b.Status != "open" {
		return "conflict"
	}
	if b.Clerk != actor {
		return "forbidden"
	}
	value, found := l.statementValue(ref)
	if !found {
		return "missing"
	}
	if attach {
		for _, other := range t.batches {
			if slices.Contains(other.Refs, ref) {
				return "duplicate"
			}
		}
		b.Refs = append(b.Refs, ref)
		b.Value += value
	} else {
		at := slices.Index(b.Refs, ref)
		if at < 0 {
			return "missing"
		}
		b.Refs = slices.Delete(b.Refs, at, at+1)
		b.Value -= value
	}
	t.batches[key] = b
	return "ok"
}

func (t Treasury) Certify(key, actor string, amount int) string {
	b := t.batches[key]
	if b.Status != "open" {
		return "conflict"
	}
	if b.Clerk == actor {
		return "forbidden"
	}
	if len(b.Refs) == 0 {
		return "incomplete"
	}
	if amount != b.Value {
		return "mismatch"
	}
	b.Status, b.Auditor = "sealed", actor
	t.batches[key] = b
	return "ok"
}

func (t *Treasury) Enqueue(key, ref string, today int) string {
	b := t.batches[ref]
	if b.Status != "sealed" {
		return "conflict"
	}
	if code := unused(t.messages, key); code != "ok" {
		return code
	}
	b.Status = "queued"
	t.batches[ref] = b
	record(&t.messages, key, trade.Message{Batch: ref, Status: "ready", Due: today})
	return "ok"
}
