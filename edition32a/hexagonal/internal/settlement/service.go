package settlement

func New(store Store, bank Bank) Execute {
	return func(c Command) Report {
		ledger := store.Load()
		code := apply(&ledger, bank, c)
		if code == "ok" && c.Op != "report" {
			store.Save(ledger)
		}
		remaining := make(map[string]int, len(ledger.Orders))
		for id, order := range ledger.Orders {
			remaining[id] = order.Units - order.Granted
		}
		return Report{
			Code: code, Period: ledger.Period, Net: ledger.Net,
			Remaining: remaining, Closed: ledger.Closed, Credits: ledger.Credits,
		}
	}
}

func apply(l *Ledger, bank Bank, c Command) string {
	switch c.Op {
	case "import":
		return l.register(c.ID, c.Units, c.Total)
	case "grant":
		return l.grant(c.Key, c.ID, c.Units)
	case "send":
		return settle(l, c.Key, bank.Send)
	case "reconcile":
		return settle(l, c.Key, bank.Lookup)
	case "reverse":
		return l.reverse(c.Key)
	case "close":
		l.closePeriod()
		return "ok"
	case "report":
		return "ok"
	default:
		return "unknown"
	}
}

func settle(l *Ledger, key string, contact func(string, int) Reply) string {
	credit, exists := l.Credits[key]
	if !exists {
		return "missing"
	}
	if credit.Status != pending {
		return "ok"
	}
	// The original key and frozen amount survive a crash between commits.
	switch contact(key, credit.Amount) {
	case Confirmed:
		credit.Status = settled
		credit.Posted = l.Period
		l.Credits[key] = credit
		l.Net += credit.Amount
		return "ok"
	case Absent:
		return "unmatched"
	case Mismatch:
		return "disputed"
	default:
		return "deferred"
	}
}
