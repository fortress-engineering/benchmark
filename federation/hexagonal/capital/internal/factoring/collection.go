package factoring

func (l *Loan) Funded() bool { return l.Start != 0 }

// Round a single day's charge first. Merely quoting a balance never moves
// ChargedTo or converts unpaid fees into principal.
func (l *Loan) FeeDue(today int64) int64 {
	if l.Status != "live" && l.Status != "overdue" && l.Status != "disputed" {
		return 0
	}
	daily := (l.PrincipalDue*l.Rate + 5000) / 10000
	return l.UnpaidFee + daily*(today-l.ChargedTo)
}

func (b *Book) applyCash(id, loan, wire string, cash int64) {
	l := b.Loans[loan]
	due := l.FeeDue(b.Today)
	fee := min(cash, due)
	principal := min(cash-fee, l.PrincipalDue)
	surplus := cash - fee - principal
	b.Recoveries[id] = Recovery{Loan: loan, Wire: wire, Day: b.Today, Cash: cash, Fee: fee, Principal: principal, Surplus: surplus}
	l.ChargedTo = b.Today
	l.UnpaidFee = due - fee
	l.PrincipalDue -= principal
	l.Surplus += surplus
	if l.UnpaidFee == 0 && l.PrincipalDue == 0 {
		l.Status = "repaid"
	}
}

func (b *Book) Collect(id, loan string, sales Receivables) string {
	if _, ok := b.Recoveries[id]; ok {
		return "duplicate"
	}
	l := b.Loans[loan]
	if err := l.require("live", "overdue"); err != "" {
		return err
	}
	inv, err := sales.Invoice(l.Invoice)
	if err != "" {
		return err
	}
	if inv.Base != l.Base || inv.Buyer != b.Caps[l.Sublimit].Buyer {
		return "mismatch"
	}
	if inv.Paid <= l.ObservedPaid {
		return "unchanged"
	}
	b.applyCash(id, loan, "", inv.Paid-l.ObservedPaid)
	l.ObservedPaid = inv.Paid
	return ""
}

func (b *Book) Recourse(id, loan, wire string, treasury Settlement) string {
	if _, ok := b.Recoveries[id]; ok {
		return "duplicate"
	}
	if err := b.Loans[loan].require("overdue"); err != "" {
		return err
	}
	cash, err := b.cash(wire, treasury)
	if err != "" {
		return err
	}
	b.applyCash(id, loan, wire, cash)
	return ""
}

func (b *Book) Age(id string) string {
	l := b.Loans[id]
	if err := l.require("live"); err != "" {
		return err
	}
	if b.Today <= l.Due {
		return "early"
	}
	l.Status = "overdue"
	return ""
}

func (l *Loan) Contest(actor string) string {
	if err := l.require("overdue"); err != "" {
		return err
	}
	if actor != l.Requester {
		return "denied"
	}
	l.Status = "disputed"
	return ""
}

func (b *Book) Uphold(id, actor string) string {
	l := b.Loans[id]
	if err := l.require("disputed"); err != "" {
		return err
	}
	if actor != b.facility(l).Underwriter {
		return "denied"
	}
	l.Status = "overdue"
	return ""
}

func (b *Book) WriteOff(id, actor string) string {
	l := b.Loans[id]
	if err := l.require("disputed"); err != "" {
		return err
	}
	if actor == l.Requester || actor == b.facility(l).Underwriter {
		return "separation"
	}
	if b.Today <= l.Due+30 {
		return "early"
	}
	l.WrittenOff = l.PrincipalDue + l.FeeDue(b.Today)
	l.PrincipalDue, l.UnpaidFee = 0, 0
	l.Status = "writtenoff"
	return ""
}

func (l *Loan) Release() string {
	if err := l.require("repaid"); err != "" {
		return err
	}
	l.Status = "released"
	return ""
}

type Position struct {
	Buyer, Status        string
	Principal, Fee, Loss int64
}

func (b *Book) Portfolio(facility string) map[string]Position {
	positions := map[string]Position{}
	for id, l := range b.Loans {
		s := b.Caps[l.Sublimit]
		if s.Facility == facility && l.Funded() {
			positions[id] = Position{s.Buyer, l.Status, l.PrincipalDue, l.FeeDue(b.Today), l.WrittenOff}
		}
	}
	return positions
}
