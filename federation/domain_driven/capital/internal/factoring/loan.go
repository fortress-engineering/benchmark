package factoring

type loan struct {
	Sublimit, Invoice, Requester                               string
	Base, InitialPaid                                          int64
	Due                                                        int
	Margin, Rate, Maximum                                      int64
	Status                                                     string
	Principal                                                  int64
	Wire                                                       string
	Start, LastApplied                                         int
	PrincipalDue, UnpaidFee, ObservedPaid, Surplus, WrittenOff int64
}

type recovery struct {
	Loan                          string
	Day                           int
	Wire                          string
	Cash, Fee, Principal, Surplus int64
}

func (l *loan) decline(actor, underwriter string) string {
	if l.Status != "proposed" {
		return "conflict"
	}
	if actor != underwriter {
		return "denied"
	}
	l.Status = "declined"
	return ""
}

func (l *loan) withdraw(actor string) string {
	if l.Status != "proposed" && l.Status != "approved" {
		return "conflict"
	}
	if actor != l.Requester {
		return "denied"
	}
	l.Status = "withdrawn"
	return ""
}

func (l *loan) disburse(wire string, principal int64, today int) string {
	if principal != l.Principal {
		return "mismatch"
	}
	l.Start, l.LastApplied = today, today
	l.Wire = wire
	l.ObservedPaid = l.InitialPaid
	l.PrincipalDue = principal
	l.Status = "live"
	return ""
}

// Read the accrued fee without moving the charge date. Principal is
// constant between recoveries, so round a single day before multiplying.
func (l *loan) feeDue(today int) int64 {
	daily := (l.PrincipalDue*l.Rate + 5000) / 10000
	return l.UnpaidFee + int64(today-l.LastApplied)*daily
}

func (l *loan) apply(id, wire string, cash int64, today int) recovery {
	fees := l.feeDue(today)
	charge := min(cash, fees)
	principal := min(cash-charge, l.PrincipalDue)
	surplus := cash - charge - principal
	l.LastApplied = today
	l.UnpaidFee = fees - charge
	l.PrincipalDue -= principal
	l.Surplus += surplus
	if l.PrincipalDue == 0 && l.UnpaidFee == 0 {
		l.Status = "repaid"
	}
	return recovery{Loan: id, Day: today, Wire: wire, Cash: cash, Fee: charge, Principal: principal, Surplus: surplus}
}

func (l *loan) collect(id, buyer string, r receivable, today int) (recovery, string) {
	if r.Base != l.Base || r.Buyer != buyer {
		return recovery{}, "mismatch"
	}
	if r.Paid <= l.ObservedPaid {
		return recovery{}, "unchanged"
	}
	entry := l.apply(id, "", r.Paid-l.ObservedPaid, today)
	l.ObservedPaid = r.Paid
	return entry, ""
}

func (l *loan) age(today int) string {
	if l.Status != "live" {
		return "conflict"
	}
	if today <= l.Due {
		return "early"
	}
	l.Status = "overdue"
	return ""
}

func (l *loan) contest(actor string) string {
	if l.Status != "overdue" {
		return "conflict"
	}
	if actor != l.Requester {
		return "denied"
	}
	l.Status = "disputed"
	return ""
}

func (l *loan) uphold(actor, underwriter string) string {
	if l.Status != "disputed" {
		return "conflict"
	}
	if actor != underwriter {
		return "denied"
	}
	l.Status = "overdue"
	return ""
}

func (l *loan) writeOff(actor, underwriter string, today int) string {
	if l.Status != "disputed" {
		return "conflict"
	}
	if actor == underwriter || actor == l.Requester {
		return "separation"
	}
	if today <= l.Due+30 {
		return "early"
	}
	l.WrittenOff = l.PrincipalDue + l.feeDue(today)
	l.PrincipalDue, l.UnpaidFee = 0, 0
	l.Status = "writtenoff"
	return ""
}

func (l *loan) release() string {
	if l.Status != "repaid" {
		return "conflict"
	}
	l.Status = "released"
	return ""
}
