// Package reporting reconciles independent bank evidence and freezes
// cumulative books without modifying the underlying treasury records.
package reporting

import "network/decision"

// Payment is the read-only evidence required from treasury.
type Payment struct {
	Amount, Posted       int
	Originator, Approver string
	Ready, Settled       bool
}
type Ledger interface {
	Payment(id string) (Payment, bool)
	SettledIDs() []string
	Totals() Totals
}

type Line struct {
	Ref                        string
	Amount                     int
	Status, Uploader, Resolver string
	Correction, Period         int
}

type Statement struct {
	Lines     map[string]*Line
	ByPayment map[string]string
}

func (s Statement) Import(id, ref string, amount int, uploader string, ledger Ledger) decision.Code {
	if s.Lines[id] != nil {
		return decision.Duplicate
	}
	p, ok := ledger.Payment(ref)
	if !ok {
		return decision.Missing
	}
	if !p.Ready && !p.Settled {
		return decision.Conflict
	}
	if amount <= 0 {
		return decision.Invalid
	}
	if _, exists := s.ByPayment[ref]; exists {
		return decision.Duplicate
	}
	line := &Line{Ref: ref, Amount: amount, Status: "open", Uploader: uploader}
	if p.Settled && amount == p.Amount {
		line.Status = "matched"
	}
	s.Lines[id] = line
	s.ByPayment[ref] = id
	return decision.OK
}

// A nil correction requests a match of the original observation.
func (l *Line) Resolve(actor string, correction *int, period int, ledger Ledger) decision.Code {
	if l == nil {
		return decision.Missing
	}
	if l.Status != "open" {
		return decision.Conflict
	}
	if actor == l.Uploader {
		return decision.Forbidden
	}
	p, _ := ledger.Payment(l.Ref)
	if !p.Settled {
		return decision.Waiting
	}
	if correction == nil {
		if l.Amount != p.Amount {
			return decision.Disputed
		}
		l.Status = "matched"
	} else {
		if *correction != p.Amount || *correction == l.Amount {
			return decision.Invalid
		}
		l.Status, l.Correction, l.Period = "corrected", *correction, period
	}
	l.Resolver = actor
	return decision.OK
}

func (s Statement) reconciled(ledger Ledger) decision.Code {
	for _, l := range s.Lines {
		if l.Status == "open" {
			return decision.Disputed
		}
	}
	for _, id := range ledger.SettledIDs() {
		if _, ok := s.ByPayment[id]; !ok {
			return "unmatched"
		}
	}
	return decision.OK
}
