package factoring

// Book owns lender-wide uniqueness. Cross-facility claims are derived
// from the original records so that reversals cannot leave stale indexes.
type Book struct {
	Today      int
	Facilities map[string]*facility
	Recoveries map[string]recovery
}

func NewBook() *Book {
	return &Book{Today: 1, Facilities: map[string]*facility{}, Recoveries: map[string]recovery{}}
}

func (b *Book) debtor(id string) (string, *facility) {
	for key, f := range b.Facilities {
		if f.Debtors[id] != nil {
			return key, f
		}
	}
	return "", nil
}

func (b *Book) loan(id string) (*facility, *loan) {
	for _, f := range b.Facilities {
		if l := f.Loans[id]; l != nil {
			return f, l
		}
	}
	return nil, nil
}

func (b *Book) invoiceClaimed(invoice string) bool {
	for _, f := range b.Facilities {
		for _, l := range f.Loans {
			if l.Invoice == invoice && l.Status != "withdrawn" && l.Status != "declined" {
				return true
			}
		}
	}
	return false
}

func (b *Book) used(wire string) bool {
	for _, f := range b.Facilities {
		for _, l := range f.Loans {
			if l.Wire == wire {
				return true
			}
		}
	}
	for _, r := range b.Recoveries {
		if r.Wire == wire {
			return true
		}
	}
	return false
}

type counterparty interface {
	activeCompany(unit string) (string, string)
	invoice(id string) (receivable, string)
	finalCash(wire string) (int64, string)
}

func (b *Book) open(id, unit, actor string, t terms, p counterparty) string {
	if b.Facilities[id] != nil {
		return "duplicate"
	}
	if !t.valid() {
		return "invalid"
	}
	company, code := p.activeCompany(unit)
	if code != "" {
		return code
	}
	b.Facilities[id] = &facility{Unit: unit, Company: company, Underwriter: actor, Terms: t, Status: "available", Debtors: map[string]*sublimit{}, Loans: map[string]*loan{}}
	return ""
}

func (b *Book) apply(id, debtor, invoice, requester string, p counterparty) string {
	if _, l := b.loan(id); l != nil {
		return "duplicate"
	}
	_, f := b.debtor(debtor)
	if f == nil {
		return "missing"
	}
	if f.Status != "available" {
		return "conflict"
	}
	if b.invoiceClaimed(invoice) {
		return "duplicate"
	}
	if requester == f.Underwriter {
		return "separation"
	}
	r, code := p.invoice(invoice)
	if code != "" {
		return code
	}
	return f.propose(id, debtor, invoice, requester, b.Today, r)
}

func (b *Book) fund(l *loan, wire string, p counterparty) string {
	if l.Status != "approved" {
		return "conflict"
	}
	if b.used(wire) {
		return "duplicate"
	}
	principal, code := p.finalCash(wire)
	if code != "" {
		return code
	}
	return l.disburse(wire, principal, b.Today)
}

func (b *Book) collect(id, ref string, p counterparty) string {
	if _, ok := b.Recoveries[id]; ok {
		return "duplicate"
	}
	f, l := b.loan(ref)
	if l == nil {
		return "missing"
	}
	if l.Status != "live" && l.Status != "overdue" {
		return "conflict"
	}
	r, code := p.invoice(l.Invoice)
	if code != "" {
		return code
	}
	entry, code := l.collect(ref, f.Debtors[l.Sublimit].Buyer, r, b.Today)
	if code != "" {
		return code
	}
	b.Recoveries[id] = entry
	return ""
}

func (b *Book) recourse(id, ref, wire string, p counterparty) string {
	if _, ok := b.Recoveries[id]; ok {
		return "duplicate"
	}
	_, l := b.loan(ref)
	if l == nil {
		return "missing"
	}
	if l.Status != "overdue" {
		return "conflict"
	}
	if b.used(wire) {
		return "duplicate"
	}
	cash, code := p.finalCash(wire)
	if code != "" {
		return code
	}
	b.Recoveries[id] = l.apply(ref, wire, cash, b.Today)
	return ""
}
