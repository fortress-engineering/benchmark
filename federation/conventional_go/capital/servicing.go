package capital

import "network/wire"

type recovery struct {
	Loan, Wire                    string
	Day                           int
	Cash, Fee, Principal, Surplus int64
}

func (b *creditBook) usedWire(id string) bool {
	for _, l := range b.Loans {
		if l.Wire == id {
			return true
		}
	}
	for _, p := range b.Recoveries {
		if p.Wire == id {
			return true
		}
	}
	return false
}

// Principal only changes on cash application or writeoff. The daily
// rounded charge is constant between these events, including in dispute.
func (l *loan) feeDue(today int) int64 {
	daily := (l.PrincipalDue*l.Rate + 5000) / 10_000
	return l.UnpaidFee + daily*int64(today-l.LastApplied)
}

func (l *loan) applyCash(p *recovery) {
	fee := l.feeDue(p.Day)
	p.Fee = min(p.Cash, fee)
	p.Principal = min(p.Cash-p.Fee, l.PrincipalDue)
	p.Surplus = p.Cash - p.Fee - p.Principal
	l.UnpaidFee = fee - p.Fee
	l.PrincipalDue -= p.Principal
	l.Surplus += p.Surplus
	l.LastApplied = p.Day
	if l.PrincipalDue == 0 && l.UnpaidFee == 0 {
		l.Status = "repaid"
	}
}

func (b *creditBook) recover(c wire.Command, call wire.Call) wire.Result {
	if b.Recoveries[c.ID] != nil {
		return code("duplicate")
	}
	l := b.Loans[c.Ref]
	if l == nil {
		return code("missing")
	}
	p := &recovery{Loan: c.Ref, Day: b.Today}
	if c.Op == "collect" {
		if l.Status != "live" && l.Status != "overdue" {
			return code("conflict")
		}
		invoice, r := lookup(call, "sales", "receivable", l.Invoice, 9)
		if r.Code != "ok" {
			return r
		}
		if number(invoice[3]) != l.Base || invoice[1] != b.Sublimits[l.Sublimit].Buyer {
			return code("mismatch")
		}
		paid := number(invoice[6])
		if paid <= l.ObservedPaid {
			return code("unchanged")
		}
		p.Cash = paid - l.ObservedPaid
		l.ObservedPaid = paid
	} else {
		if l.Status != "overdue" {
			return code("conflict")
		}
		if b.usedWire(c.Key) {
			return code("duplicate")
		}
		transfer, r := lookup(call, "treasury", "wire", c.Key, 8)
		if r.Code != "ok" {
			return r
		}
		if transfer[7] != "final" {
			return code("waiting")
		}
		p.Wire, p.Cash = c.Key, number(transfer[1])
	}
	l.applyCash(p)
	b.Recoveries[c.ID] = p
	return code("ok")
}

func (l *loan) service(c wire.Command, today int, underwriter string) wire.Result {
	switch c.Op {
	case "exposure":
		if l.Wire == "" {
			return code("conflict")
		}
		return row(c.ID, "%d:%d:%d:%d:%d", l.PrincipalDue, l.feeDue(today), l.ObservedPaid, l.Surplus, l.WrittenOff)
	case "age":
		if l.Status != "live" {
			return code("conflict")
		}
		if int64(today) <= l.Due {
			return code("early")
		}
		l.Status = "overdue"
	case "contest":
		if l.Status != "overdue" {
			return code("conflict")
		}
		if c.Actor != l.Requester {
			return code("denied")
		}
		l.Status = "disputed"
	case "uphold":
		if l.Status != "disputed" {
			return code("conflict")
		}
		if c.Actor != underwriter {
			return code("denied")
		}
		l.Status = "overdue"
	case "writeoff":
		if l.Status != "disputed" {
			return code("conflict")
		}
		if c.Actor == l.Requester || c.Actor == underwriter {
			return code("separation")
		}
		if int64(today) <= l.Due+30 {
			return code("early")
		}
		l.WrittenOff = l.PrincipalDue + l.feeDue(today)
		l.PrincipalDue, l.UnpaidFee = 0, 0
		l.Status = "writtenoff"
	case "release":
		if l.Status != "repaid" {
			return code("conflict")
		}
		l.Status = "released"
	default:
		return code("unknown")
	}
	return code("ok")
}
