package reporting

import "network/decision"

type Totals struct {
	Gross, Tax, Cash, Reserved int
}

type Close struct {
	Totals
	Delta int
}

type Amendment struct {
	Ref                    string
	OriginalPeriod, Amount int
	Actor                  string
	BookingPeriod          int
}

type Books struct {
	Period int
	Statement
	Closed     map[int]Close
	Amendments map[string]Amendment
}

func New() Books {
	return Books{Period: 1, Statement: Statement{Lines: make(map[string]*Line), ByPayment: make(map[string]string)}, Closed: make(map[int]Close), Amendments: make(map[string]Amendment)}
}

func (b *Books) Close(day int, ledger Ledger) decision.Code {
	if day != b.Period {
		return "stale"
	}
	if d := b.reconciled(ledger); d != decision.OK {
		return d
	}
	snapshot := Close{Totals: ledger.Totals()}
	for _, a := range b.Amendments {
		snapshot.Delta += a.Amount
	}
	b.Closed[day] = snapshot
	b.Period++
	return decision.OK
}

func (b Books) Amend(id, ref string, day, delta int, actor string, ledger Ledger) decision.Code {
	if _, ok := b.Amendments[id]; ok {
		return decision.Duplicate
	}
	if _, ok := b.Closed[day]; !ok {
		return decision.Missing
	}
	p, ok := ledger.Payment(ref)
	if !ok {
		return decision.Missing
	}
	if p.Posted != day {
		return decision.Conflict
	}
	if actor == p.Originator || actor == p.Approver {
		return decision.Forbidden
	}
	adjusted := p.Amount + delta
	for _, a := range b.Amendments {
		if a.Ref == ref {
			adjusted += a.Amount
		}
	}
	if delta == 0 || adjusted < 0 || adjusted > 2*p.Amount {
		return decision.Invalid
	}
	b.Amendments[id] = Amendment{Ref: ref, OriginalPeriod: day, Amount: delta, Actor: actor, BookingPeriod: b.Period}
	return decision.OK
}
