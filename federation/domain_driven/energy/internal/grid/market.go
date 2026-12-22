package grid

// The market enforces uniqueness across all rounds while each round owns
// its award and payment history. Lookups are scoped to a single transaction.
type market struct {
	rounds                map[string]*round
	bids, lines, invoices map[string]string
	periods, receipts     map[string]bool
}

func index(rounds map[string]*round) market {
	m := market{
		rounds: rounds, bids: make(map[string]string), lines: make(map[string]string),
		invoices: make(map[string]string), periods: make(map[string]bool), receipts: make(map[string]bool),
	}
	for id, r := range rounds {
		for key := range r.Bids {
			m.bids[key] = id
		}
		for key, l := range r.Lines {
			m.lines[key] = id
			if l.Status != "removed" {
				m.periods[l.Period] = true
			}
		}
		for key, p := range r.Invoices {
			m.invoices[key] = id
			for wireID := range p.Payments {
				m.receipts[wireID] = true
			}
		}
	}
	return m
}

func (m market) invite(id, unit, buyer string, first, volume, ceiling int, authority authorization) string {
	if m.rounds[id] != nil {
		return "duplicate"
	}
	if !positive(first) || !positive(volume) || !positive(ceiling) {
		return "invalid"
	}
	if code := authority.activeUnit(unit); code != "ok" {
		return code
	}
	m.rounds[id] = &round{
		Unit: unit, Buyer: buyer, First: first, Volume: volume, Ceiling: ceiling, Status: "bidding",
		Bids: make(map[string]*bid), Lines: make(map[string]*line), Invoices: make(map[string]*remittance),
	}
	return "ok"
}

type usageLookup func(period string) (consumption, string)

func (m market) allocate(id, roundID, period string, lookup usageLookup) string {
	if _, used := m.lines[id]; used {
		return "duplicate"
	}
	r := m.rounds[roundID]
	if r == nil {
		return "missing"
	}
	if r.Status != "committed" {
		return "conflict"
	}
	if m.periods[period] {
		return "duplicate"
	}
	usage, code := lookup(period)
	if code != "ok" {
		return code
	}
	return r.attach(id, period, usage)
}

type receiptLookup func(wireID string) (principal int, code string)

func (m market) settle(id, wireID string, lookup receiptLookup) string {
	roundID, found := m.invoices[id]
	if !found {
		return "missing"
	}
	p := m.rounds[roundID].Invoices[id]
	if p.Status != "approved" && p.Status != "partial" {
		return "conflict"
	}
	if m.receipts[wireID] {
		return "duplicate"
	}
	principal, code := lookup(wireID)
	if code != "ok" {
		return code
	}
	return p.apply(wireID, principal)
}
