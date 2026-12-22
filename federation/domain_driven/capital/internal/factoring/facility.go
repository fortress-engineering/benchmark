// Package factoring models a facility as the consistency boundary for
// credit decisions. Debtors and loans belong to that facility for life.
package factoring

type terms struct {
	Limit, Margin, Fee int64
}

func (t terms) valid() bool {
	return t.Limit > 0 && t.Limit <= 1000000 && t.Margin >= 1 && t.Margin <= 9000 && t.Fee >= 0 && t.Fee <= 100
}

type facility struct {
	Unit, Company, Underwriter, Status string
	Terms                              terms
	Debtors                            map[string]*sublimit
	Loans                              map[string]*loan
}

type sublimit struct {
	Buyer string
	Cap   int64
}

// Derive both totals from the same outstanding balances. Funding exchanges
// an approval for debt without a transient release of credit.
func (f *facility) committed(debtor string) int64 {
	var total int64
	for _, l := range f.Loans {
		if debtor != "" && l.Sublimit != debtor {
			continue
		}
		if l.Status == "approved" {
			total += l.Principal
		} else {
			total += l.PrincipalDue
		}
	}
	return total
}

func (f *facility) changeAvailability(from, to string) string {
	if f.Status != from {
		return "conflict"
	}
	f.Status = to
	return ""
}

func (f *facility) revise(t terms) string {
	if f.Status != "available" {
		return "conflict"
	}
	if !t.valid() {
		return "invalid"
	}
	if t.Limit < f.committed("") {
		return "limit"
	}
	f.Terms = t
	return ""
}

func (f *facility) cap(id, buyer string, amount int64) string {
	if f.Status != "available" {
		return "conflict"
	}
	for _, s := range f.Debtors {
		if s.Buyer == buyer {
			return "duplicate"
		}
	}
	if amount < 1 || amount > 1000000 {
		return "invalid"
	}
	f.Debtors[id] = &sublimit{Buyer: buyer, Cap: amount}
	return ""
}

func (f *facility) adjust(id string, amount int64) string {
	if amount < 1 || amount > 1000000 {
		return "invalid"
	}
	if amount < f.committed(id) {
		return "exposure"
	}
	f.Debtors[id].Cap = amount
	return ""
}

type receivable struct {
	Buyer      string
	Base, Paid int64
	Due        int
	Open       bool
}

func (f *facility) propose(id, debtor, invoice, requester string, today int, r receivable) string {
	if r.Buyer != f.Debtors[debtor].Buyer {
		return "mismatch"
	}
	outstanding := r.Base - r.Paid
	if !r.Open || outstanding <= 0 {
		return "settled"
	}
	if r.Due <= today {
		return "late"
	}
	if outstanding > 1000000 {
		return "invalid"
	}
	maximum := outstanding * f.Terms.Margin / 10000
	if maximum == 0 {
		return "small"
	}
	f.Loans[id] = &loan{
		Sublimit: debtor, Invoice: invoice, Requester: requester, Base: r.Base, InitialPaid: r.Paid, Due: r.Due,
		Margin: f.Terms.Margin, Rate: f.Terms.Fee, Maximum: maximum, Status: "proposed",
	}
	return ""
}

type authorizeRelease func(unit string) string

func (f *facility) approve(l *loan, actor string, amount int64, today int, sign authorizeRelease) string {
	if l.Status != "proposed" {
		return "conflict"
	}
	if actor != f.Underwriter {
		return "denied"
	}
	if f.Status != "available" {
		return "conflict"
	}
	if today >= l.Due {
		return "late"
	}
	if amount < 1 || amount > l.Maximum {
		return "invalid"
	}
	if f.committed("")+amount > f.Terms.Limit {
		return "limit"
	}
	if f.committed(l.Sublimit)+amount > f.Debtors[l.Sublimit].Cap {
		return "exposure"
	}
	if code := sign(f.Unit); code != "" {
		return code
	}
	l.Principal = amount
	l.Status = "approved"
	return ""
}
