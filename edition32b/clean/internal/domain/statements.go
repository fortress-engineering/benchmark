package domain

type Line struct {
	TransferID, Status, Uploader, Resolver string
	Amount, Correction, Period             int
}

func (t Transfer) AcceptsEvidence() bool {
	return t.Status == "ready" || t.Status == "settled"
}
func (t Transfer) Statement(id string, amount int, actor string) *Line {
	line := &Line{TransferID: id, Amount: amount, Uploader: actor, Status: "open"}
	if t.Status == "settled" && t.Amount == amount {
		line.Status = "matched"
	}
	return line
}

func (line *Line) Resolve(t *Transfer, actor string, correct bool, amount, period int) Fault {
	if line.Status != "open" {
		return Conflict
	}
	if line.Uploader == actor {
		return Forbidden
	}
	if t.Status != "settled" {
		return Waiting
	}
	if correct {
		if amount != t.Amount || amount == line.Amount {
			return Invalid
		}
		line.Status, line.Correction, line.Period = "corrected", amount, period
	} else {
		if line.Amount != t.Amount {
			return Disputed
		}
		line.Status = "matched"
	}
	line.Resolver = actor
	return ""
}

// Evidence is indexed by transfer. An open line blocks close even if the
// corresponding bank confirmation has yet to arrive.
func (l *Ledger) Close(day int, evidence map[string]*Line, transfers map[string]*Transfer) (Book, Fault) {
	if day != l.Period {
		return Book{}, "stale"
	}
	for _, line := range evidence {
		if line.Status == "open" {
			return Book{}, Disputed
		}
	}
	for id, t := range transfers {
		if t.Status == "settled" && evidence[id] == nil {
			return Book{}, "unmatched"
		}
	}
	l.Period++
	return l.Book, ""
}

type Amendment struct {
	TransferID, Actor                     string
	OriginalPeriod, Amount, BookingPeriod int
}

func (l *Ledger) Amend(t *Transfer, a Amendment) Fault {
	if t.Posted != a.OriginalPeriod {
		return Conflict
	}
	if !t.Independent(a.Actor) {
		return Forbidden
	}
	next := t.Adjustment + a.Amount
	if a.Amount == 0 || next < -t.Amount || next > t.Amount {
		return Invalid
	}
	t.Adjustment = next
	l.Amendments += a.Amount
	return ""
}
