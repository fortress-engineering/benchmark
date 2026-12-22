package factoring

func (b *Book) Apply(id, sublimit, invoice, requester string, sales Receivables) string {
	if b.Loans[id] != nil {
		return "duplicate"
	}
	s := b.Caps[sublimit]
	if s == nil {
		return "missing"
	}
	f := b.Facilities[s.Facility]
	if err := f.require("available"); err != "" {
		return err
	}
	for _, l := range b.Loans {
		if l.Invoice == invoice && l.Status != "withdrawn" && l.Status != "declined" {
			return "duplicate"
		}
	}
	if requester == f.Underwriter {
		return "separation"
	}
	inv, err := sales.Invoice(invoice)
	if err != "" {
		return err
	}
	if inv.Buyer != s.Buyer {
		return "mismatch"
	}
	balance := inv.Base - inv.Paid
	if !inv.Open || balance <= 0 {
		return "settled"
	}
	if inv.Due <= b.Today {
		return "late"
	}
	if !positive(balance) {
		return "invalid"
	}
	maximum := balance * f.Margin / 10000
	if maximum == 0 {
		return "small"
	}
	b.Loans[id] = &Loan{Sublimit: sublimit, Invoice: invoice, Requester: requester, Base: inv.Base, InitialPaid: inv.Paid, ObservedPaid: inv.Paid, Due: inv.Due, Margin: f.Margin, Rate: f.Fee, Maximum: maximum, Status: "proposed"}
	return ""
}

func (l *Loan) require(states ...string) string {
	if l == nil {
		return "missing"
	}
	for _, s := range states {
		if l.Status == s {
			return ""
		}
	}
	return "conflict"
}

func (b *Book) facility(l *Loan) *Facility { return b.Facilities[b.Caps[l.Sublimit].Facility] }

func (b *Book) Decline(id, actor string) string {
	l := b.Loans[id]
	if err := l.require("proposed"); err != "" {
		return err
	}
	if actor != b.facility(l).Underwriter {
		return "denied"
	}
	l.Status = "declined"
	return ""
}

func (l *Loan) Withdraw(actor string) string {
	if err := l.require("proposed", "approved"); err != "" {
		return err
	}
	if actor != l.Requester {
		return "denied"
	}
	l.Status = "withdrawn"
	return ""
}

func (b *Book) Approve(id, actor, mandate string, amount int64, charter Authority) string {
	l := b.Loans[id]
	if err := l.require("proposed"); err != "" {
		return err
	}
	s := b.Caps[l.Sublimit]
	f := b.Facilities[s.Facility]
	if actor != f.Underwriter {
		return "denied"
	}
	if err := f.require("available"); err != "" {
		return err
	}
	if b.Today >= l.Due {
		return "late"
	}
	if !positive(amount) || amount > l.Maximum {
		return "invalid"
	}
	if b.Committed(s.Facility, "")+amount > f.Limit {
		return "limit"
	}
	if b.Committed(s.Facility, l.Sublimit)+amount > s.Cap {
		return "exposure"
	}
	if err := charter.Release(id, actor, mandate, f.Unit, amount); err != "" {
		return err
	}
	l.Status = "approved"
	l.Principal = amount
	return ""
}

// Both funding and recourse consume the transfer permanently.
func (b *Book) cash(wire string, treasury Settlement) (int64, string) {
	for _, l := range b.Loans {
		if l.Wire == wire {
			return 0, "duplicate"
		}
	}
	for _, r := range b.Recoveries {
		if r.Wire == wire {
			return 0, "duplicate"
		}
	}
	principal, final, err := treasury.Transfer(wire)
	if err != "" {
		return 0, err
	}
	if !final {
		return 0, "waiting"
	}
	return principal, ""
}

func (b *Book) Fund(id, wire string, treasury Settlement) string {
	l := b.Loans[id]
	if err := l.require("approved"); err != "" {
		return err
	}
	cash, err := b.cash(wire, treasury)
	if err != "" {
		return err
	}
	if cash != l.Principal {
		return "mismatch"
	}
	l.Wire = wire
	l.Start = b.Today
	l.ChargedTo = b.Today
	l.PrincipalDue = l.Principal
	l.Status = "live"
	return ""
}
