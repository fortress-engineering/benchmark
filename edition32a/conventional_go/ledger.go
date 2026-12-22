package main

import "pilot/wire"

type order struct {
	Units, Total, Granted int
}

type ledger struct {
	Period  int
	Net     int
	Orders  map[string]order
	Credits map[string]wire.Credit
	Closed  map[int]int
}

func newLedger() *ledger {
	return &ledger{
		Period:  1,
		Orders:  make(map[string]order),
		Credits: make(map[string]wire.Credit),
		Closed:  make(map[int]int),
	}
}

func (l *ledger) apply(c wire.Command, bank bankAdapter) string {
	switch c.Op {
	case "import":
		return l.importOrder(c.ID, c.Units, c.Total)
	case "grant":
		return l.grant(c.Key, c.ID, c.Units)
	case "send", "reconcile", "reverse":
		return l.updateCredit(c.Op, c.Key, bank)
	case "close":
		l.Closed[l.Period] = l.Net
		l.Period++
		return "ok"
	case "report":
		return "ok"
	default:
		return "unknown"
	}
}

const maxUnits = 10_000

func (l *ledger) importOrder(id string, units, total int) string {
	if id == "" || units < 1 || units > maxUnits || total < 1 || total > 10_000_000_000 {
		return "invalid"
	}
	if _, exists := l.Orders[id]; exists {
		return "duplicate"
	}
	l.Orders[id] = order{Units: units, Total: total}
	return "ok"
}

func (l *ledger) grant(key, id string, units int) string {
	if key == "" || id == "" || units < 1 || units > maxUnits {
		return "invalid"
	}
	if credit, exists := l.Credits[key]; exists {
		if credit.ID == id && credit.Units == units {
			return "ok"
		}
		return "conflict"
	}
	o, exists := l.Orders[id]
	if !exists {
		return "missing"
	}
	if o.Granted+units > o.Units {
		return "shortage"
	}

	// Round cumulative shares so the final grant includes every remaining cent.
	before := o.Total * o.Granted / o.Units
	after := o.Total * (o.Granted + units) / o.Units
	amount := after - before
	if amount == 0 {
		return "dust"
	}
	o.Granted += units
	l.Orders[id] = o
	l.Credits[key] = wire.Credit{ID: id, Status: "pending", Units: units, Amount: amount}
	return "ok"
}

func (l *ledger) updateCredit(op, key string, bank bankAdapter) string {
	credit, exists := l.Credits[key]
	if !exists {
		return "missing"
	}
	if op == "reverse" {
		if credit.Status != "settled" {
			return "conflict"
		}
		// Correct the money in this period. The units remain quarantined.
		credit.Status = "reversed"
		credit.Reversed = l.Period
		l.Net -= credit.Amount
	} else {
		if credit.Status != "pending" {
			return "ok"
		}
		if code := bank.settle(op, key, credit.Amount); code != "ok" {
			return code
		}
		credit.Status = "settled"
		credit.Posted = l.Period
		l.Net += credit.Amount
	}
	l.Credits[key] = credit
	return "ok"
}
